package apns

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/net/proxy"
)

type Proxy struct {
	Host     string `json:"host"`     // 代理地址
	Port     int    `json:"port"`     // 代理端口
	User     string `json:"user"`     // 代理用户（可选）
	Password string `json:"password"` // 代理密码（可选）
}

func (p Proxy) Validate() map[string]string {
	errors := make(map[string]string)
	// 当任一字段存在时进行验证
	if p.Host != "" || p.Port != 0 || p.User != "" || p.Password != "" {
		switch {
		case p.Host == "":
			errors["host"] = "host required when using proxy"
		case p.Port <= 0 || p.Port > 65535:
			errors["port"] = "port must be 1-65535"
		case p.User == "" && p.Password != "":
			errors["user"] = "user required when password is set"
		case p.User != "" && p.Password == "":
			errors["password"] = "password required when user is set"
		}
	}

	return errors
}

type ApnsClient struct {
	tokenRespChan       chan *ApnsPacket
	conn                *tls.Conn
	receiveBuffer       bytes.Buffer
	key                 *rsa.PrivateKey
	certBlock           *pem.Block
	AuthToken           []byte
	ResponseToken       []byte
	NotificationPayload *NotificationPayload
	ReadyOkState        *bool
	ConnectState        bool
	Proxy               *Proxy
	keepAliveTicker     *time.Ticker
	keepAliveDone       chan struct{}
	keepAliveMu         sync.Mutex
	PreConnectState     byte
	AppName             string
	CertPEM             []byte // PEM格式的证书内容[8](@ref)
	KeyPEM              []byte // PEM格式的私钥内容[8](@ref)
	certJSON            []byte
	pushMu              sync.Mutex
	lastPush            *PushRecord
}

// PushRecord is the last notification received from APNS.
type PushRecord struct {
	Payload    []byte               `json:"payload,omitempty"`
	Parsed     *NotificationPayload `json:"parsed,omitempty"`
	Error      string               `json:"error,omitempty"`
	ReceivedAt time.Time            `json:"received_at"`
}

// LastPush returns a copy of the last notification received from APNS.
func (client *ApnsClient) LastPush() *PushRecord {
	client.pushMu.Lock()
	defer client.pushMu.Unlock()
	if client.lastPush == nil {
		return nil
	}
	record := *client.lastPush
	if record.Payload != nil {
		record.Payload = append([]byte(nil), record.Payload...)
	}
	return &record
}

type NotificationPayload struct {
	APS struct {
		ContentAvailable int `json:"content-available"`
	} `json:"aps"`
	PushEventID         string `json:"push_event_id"`
	PushServerTimestamp string `json:"push_server_timestamp"`
	PushID              string `json:"push_id"`
	Regcode             string `json:"regcode"`
	C                   int    `json:"c"`
	ID                  string `json:"id"`
}

func NewApnsClient() *ApnsClient {
	return &ApnsClient{
		Proxy: &Proxy{
			Host:     "",
			Port:     0,
			User:     "",
			Password: "",
		},
	}
}
func (client *ApnsClient) SetProxy(proxy *Proxy) {
	client.Proxy = proxy
}

func (client *ApnsClient) GetPushCertJSON() []byte {
	return append([]byte(nil), client.certJSON...)
}

type StorePushCertificate struct {
	Cert string `json:"cert"`
	Key  string `json:"key"`
}

const defaultPushCertDir = `C:\apnsCert`

func pushCertDir() string {
	if dir := os.Getenv("APNS_CERT_DIR"); dir != "" {
		return dir
	}
	return defaultPushCertDir
}

// SavePushCertData 保存证书，并返回写入文件的 JSON 数据。
func SavePushCertData(certBlock *pem.Block, key *rsa.PrivateKey) ([]byte, error) {
	if certBlock == nil || len(certBlock.Bytes) == 0 {
		return nil, errors.New("证书内容为空")
	}
	if key == nil {
		return nil, errors.New("私钥为空")
	}

	data := StorePushCertificate{
		Cert: base64.StdEncoding.EncodeToString(pem.EncodeToMemory(certBlock)),
		Key: base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: x509.MarshalPKCS1PrivateKey(key),
		})),
	}
	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("JSON序列化失败: %w", err)
	}

	dir := pushCertDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("创建目录失败: %w", err)
	}

	filePath := filepath.Join(dir, uuid.NewString()+".json")
	if err := os.WriteFile(filePath, jsonData, 0600); err != nil {
		return nil, fmt.Errorf("文件写入失败: %w", err)
	}

	return jsonData, nil
}

func generateAndSavePushCertificate(
	proxyConfig *Proxy,
) (*rsa.PrivateKey, *pem.Block, tls.Certificate, []byte, error) {
	key, certBlock, err := GeneratePushCert(proxyConfig)
	if err != nil {
		return nil, nil, tls.Certificate{}, nil, fmt.Errorf("证书生成失败: %w", err)
	}
	if certBlock == nil || certBlock.Type != "CERTIFICATE" {
		return nil, nil, tls.Certificate{}, nil, errors.New("无效证书类型")
	}

	jsonData, err := SavePushCertData(certBlock, key)
	if err != nil {
		return nil, nil, tls.Certificate{}, nil, fmt.Errorf("保存证书失败: %w", err)
	}
	cert := tls.Certificate{
		Certificate: [][]byte{certBlock.Bytes},
		PrivateKey:  key,
	}
	return key, certBlock, cert, jsonData, nil
}
func (client *ApnsClient) LoadPushCertConnect(jsonPath string) (int, error) {
	if jsonPath == "" {
		return 1, errors.New("证书 JSON 路径不能为空")
	}

	data, err := os.ReadFile(jsonPath)
	if err != nil {
		return 1, fmt.Errorf("读取证书 JSON 文件失败: %w", err)
	}
	return client.LoadPushCertConnectJson(data)
}

// LoadPushCertConnectJson 从 JSON 数据加载证书并建立 APNS 连接。
func (client *ApnsClient) LoadPushCertConnectJson(jsonData []byte) (int, error) {
	if len(bytes.TrimSpace(jsonData)) == 0 {
		return 1, errors.New("证书 JSON 数据不能为空")
	}

	var stored StorePushCertificate
	if err := json.Unmarshal(jsonData, &stored); err != nil {
		return 1, fmt.Errorf("解析证书 JSON 数据失败: %w", err)
	}
	key, certBlock, cert, err := parseStoredCertificate(stored)
	if err != nil {
		return 1, err
	}
	code, err := client.connectWithCertificate(key, certBlock, cert)
	if err != nil {
		return code, err
	}
	client.certJSON = append([]byte(nil), jsonData...)
	return 0, nil
}

func parseStoredCertificate(stored StorePushCertificate) (*rsa.PrivateKey, *pem.Block, tls.Certificate, error) {
	certBytes, err := base64.StdEncoding.DecodeString(stored.Cert)
	if err != nil {
		return nil, nil, tls.Certificate{}, fmt.Errorf("解码证书失败: %w", err)
	}
	keyBytes, err := base64.StdEncoding.DecodeString(stored.Key)
	if err != nil {
		return nil, nil, tls.Certificate{}, fmt.Errorf("解码私钥失败: %w", err)
	}

	certBlock, rest := pem.Decode(certBytes)
	if certBlock == nil {
		certBlock = &pem.Block{Type: "CERTIFICATE", Bytes: certBytes}
	} else if len(bytes.TrimSpace(rest)) != 0 {
		return nil, nil, tls.Certificate{}, errors.New("证书包含多余数据")
	}

	keyBlock, _ := pem.Decode(keyBytes)
	if keyBlock != nil {
		keyBytes = keyBlock.Bytes
	}
	key, err := x509.ParsePKCS1PrivateKey(keyBytes)
	if err != nil {
		return nil, nil, tls.Certificate{}, fmt.Errorf("解析私钥失败: %w", err)
	}
	cert := tls.Certificate{
		Certificate: [][]byte{certBlock.Bytes},
		PrivateKey:  key,
	}
	return key, certBlock, cert, nil
}

func (client *ApnsClient) dial(network, address string) (net.Conn, error) {
	baseDialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	if client.Proxy == nil || client.Proxy.Host == "" {
		return baseDialer.Dial(network, address)
	}
	if validation := client.Proxy.Validate(); len(validation) != 0 {
		return nil, fmt.Errorf("代理配置无效: %v", validation)
	}

	proxyAddr := fmt.Sprintf("%s:%d", client.Proxy.Host, client.Proxy.Port)
	var auth *proxy.Auth
	if client.Proxy.User != "" {
		auth = &proxy.Auth{User: client.Proxy.User, Password: client.Proxy.Password}
	}
	proxyDialer, err := proxy.SOCKS5("tcp", proxyAddr, auth, baseDialer)
	if err != nil {
		return nil, fmt.Errorf("代理初始化失败: %w", err)
	}
	return proxyDialer.Dial(network, address)
}

func (client *ApnsClient) connectWithCertificate(
	key *rsa.PrivateKey,
	certBlock *pem.Block,
	cert tls.Certificate,
) (int, error) {
	courier, err := getRandomCourierHost()
	if err != nil {
		return 2, fmt.Errorf("获取服务器地址失败: %w", err)
	}
	rawConn, err := client.dial("tcp", courier)
	if err != nil {
		return 1, fmt.Errorf("服务器连接失败: %w", err)
	}

	tlsConn := tls.Client(rawConn, &tls.Config{
		Certificates:       []tls.Certificate{cert},
		MinVersion:         tls.VersionTLS12,
		MaxVersion:         tls.VersionTLS13,
		ServerName:         "windows.courier.push.apple.com",
		InsecureSkipVerify: true,
	})
	if err := tlsConn.Handshake(); err != nil {
		rawConn.Close()
		return 6, fmt.Errorf("TLS握手失败: %w", err)
	}
	client.conn = tlsConn
	client.key = key
	client.certBlock = certBlock
	go client.dataHandler()
	client.perSendConnect()
	return 0, nil
}

func (client *ApnsClient) Connect() (int, error) {
	key, certBlock, cert, jsonData, err := generateAndSavePushCertificate(client.Proxy)
	if err != nil {
		return 3, err
	}
	code, err := client.connectWithCertificate(key, certBlock, cert)
	if err != nil {
		return code, err
	}
	client.certJSON = jsonData
	return 0, nil
}
func (client *ApnsClient) Close() {
	client.KeepAlivePoolStop()
	if client.conn != nil {
		_ = client.conn.Close()
		client.conn = nil
	}
}
func (client *ApnsClient) send(request *ApnsPacket) error {
	if client.conn == nil {
		return errors.New("APNS connection is not established")
	}
	data := EncodePacket(*request)
	_, err := client.conn.Write(data)
	return err
}

func (client *ApnsClient) perSendConnect() {
	var Fields = map[int][]byte{}
	flags := uint32(0b01000001)
	flagsBuffer := make([]byte, 4)
	binary.BigEndian.PutUint32(flagsBuffer, flags)
	Fields[0x2] = []byte{0x01}
	Fields[0x5] = flagsBuffer
	Fields[0xc] = client.certBlock.Bytes
	nonce := make([]byte, 17)
	// 时间戳处理 (精确到毫秒，大端序写入)
	binary.BigEndian.PutUint64(nonce[1:9], uint64(time.Now().UnixMilli()))
	// 随机部分填充 (8字节)
	if _, err := rand.Read(nonce[9:17]); err != nil {
		panic(err)
	}
	Fields[0xd] = nonce
	// 创建 SHA-1 哈希对象
	// 签名计算 (关键修正点)
	hash := sha1.New()
	hash.Write(nonce) // 直接使用二进制 nonce，无需 hex 转换
	hashSum := hash.Sum(nil)

	signature, err := rsa.SignPKCS1v15(rand.Reader, client.key, crypto.SHA1, hashSum)
	if err != nil {
		panic(err)
	}
	// 添加签名头
	signedData := append([]byte{0x01, 0x01}, signature...)
	Fields[0xe] = signedData

	var apnsPacket = ApnsPacket{
		Id:     APNSPayloadConnect,
		Fields: Fields,
	}
	client.send(&apnsPacket)
}
func (client *ApnsClient) receiveHandler() {
	if client.receiveBuffer.Len() > 5 {
		data := make([]byte, client.receiveBuffer.Len())
		client.receiveBuffer.Read(data)
		packet, err := DecodePacket(data)
		if err != nil {
			println("DecodePacket:", err.Error())
		} else {
			switch packet.Id {

			case APNSPayloadNotification:
				client.notificationHandler(&packet)
			case APNSPayloadReady:
				client.connectHandler(&packet)
				break
			case APNSPayloadKeepAliveAck:
			case APNSPayloadTokenResponse:
				client.tokenResponseHandler(&packet)
				break
			case APNSPayloadNoStorage:
				//println("receive APNSPayload type:APNSPayloadNoStorage")
			default:
				println("receive APNSPayload type:", packet.Id)
				break
			}

		}

	}
}
func (client *ApnsClient) tokenResponseHandler(packet *ApnsPacket) {
	var token = packet.Fields[2]
	client.ResponseToken = token
	if client.tokenRespChan != nil {
		client.tokenRespChan <- packet
	}

}
func (client *ApnsClient) SendAck(id []byte) {
	var Fields = map[int][]byte{}
	Fields[1] = client.AuthToken
	Fields[4] = id
	Fields[8] = []byte{0}
	var apnsPacket = ApnsPacket{
		Id:     APNSPayloadAck,
		Fields: Fields,
	}
	client.send(&apnsPacket)
}
func (client *ApnsClient) SetFilter(topics []string) {
	var hashes = []byte{}
	for _, topic := range topics {
		h := sha1.New()
		h.Write([]byte(topic))
		hashes = append(hashes, h.Sum(nil)...)
	}
	var Fields = map[int][]byte{}
	Fields[1] = client.AuthToken
	Fields[2] = hashes
	var apnsPacket = ApnsPacket{
		Id:     APNSPayloadFilter,
		Fields: Fields,
	}
	client.send(&apnsPacket)
}
func (client *ApnsClient) GetAppToken(appName string) ([]byte, error) {
	var Fields = map[int][]byte{}
	nonce := uint16(0)
	appID := make([]byte, 2)
	binary.BigEndian.PutUint16(appID, nonce)
	Fields[3] = appID
	h := sha1.New()
	h.Write([]byte(appName))
	var topic_hash = h.Sum(nil)
	Fields[2] = topic_hash
	var auth_token = client.AuthToken
	Fields[1] = auth_token
	var apnsPacket = ApnsPacket{
		Id:     APNSPayloadGetToken,
		Fields: Fields,
	}
	client.AppName = appName
	client.send(&apnsPacket)
	tokenRespChan := make(chan *ApnsPacket, 1)
	client.tokenRespChan = tokenRespChan
	defer func() { client.tokenRespChan = nil }()
	select {
	case tokenResp := <-tokenRespChan:
		if tokenResp == nil {
			return nil, errors.New("GetAppToken failed")
		}
		return client.ResponseToken, nil
	case <-time.After(30 * time.Second):
		return nil, errors.New("GetAppToken timeout")
	}

}
func (client *ApnsClient) notificationHandler(packet *ApnsPacket) {
	/*token := packet.Fields[0x1]
	topicHash := packet.Fields[0x2]*/
	payload := packet.Fields[0x3]
	messageID := packet.Fields[0x4]
	/*	expiry := packet.Fields[0x5]
		timestamp := packet.Fields[0x6]
		storageFlags := packet.Fields[0x9]
		priority := packet.Fields[0xd]
		baseToken := packet.Fields[0xf]
		tracingUUID := packet.Fields[0x15]
		correlationID := packet.Fields[0x18]
		apnFlags := packet.Fields[0x1a]
		pushType := packet.Fields[0x1c]
		lastRTT := packet.Fields[0x19]*/
	/*	fmt.Println("Token:", token)
		fmt.Println("Topic Hash:", topicHash)
		fmt.Println("Payload:", payload)*/
	/*fmt.Println("Message ID:", messageID)*/
	/*	fmt.Println("Expiry:", expiry)
		fmt.Println("Timestamp:", timestamp)
		fmt.Println("Storage Flags:", storageFlags)
		fmt.Println("Priority:", priority)
		fmt.Println("Base Token:", baseToken)
		fmt.Println("Tracing UUID:", tracingUUID)
		fmt.Println("Correlation ID:", correlationID)
		fmt.Println("APN Flags:", apnFlags)
		fmt.Println("Push Type:", pushType)
		fmt.Println("Last RTT:", lastRTT)*/
	client.SendAck(messageID)
	record := &PushRecord{
		Payload:    append([]byte(nil), payload...),
		ReceivedAt: time.Now(),
	}
	var notificationPayload NotificationPayload
	if err := json.Unmarshal(payload, &notificationPayload); err != nil {
		record.Error = err.Error()
		fmt.Println(err)
	} else {
		record.Parsed = &notificationPayload
		client.NotificationPayload = &notificationPayload
	}
	client.pushMu.Lock()
	client.lastPush = record
	client.pushMu.Unlock()
}
func (client *ApnsClient) connectHandler(packet *ApnsPacket) {
	stateData, _ := packet.Fields[0x1]
	if len(stateData) == 0 {
		return
	}
	state := stateData[0]
	client.PreConnectState = state
	switch state {
	case 0:
		newToken, ok := packet.Fields[0x3]
		if !ok {
			// handle the case where the key is not present in the map
		} else {
			client.AuthToken = newToken
		}
		//timestamp := int64(binary.BigEndian.Uint64(packet.Fields[10]))
		go client.KeepAlivePoolStart()
		client.setState(1)
		break
	case 1:
		break
	}
}
func (client *ApnsClient) keepAlive() {
	var Fields = map[int][]byte{}
	var apnsPacket = ApnsPacket{
		Id:     APNSPayloadKeepAliveSend,
		Fields: Fields,
	}
	client.send(&apnsPacket)
}

func (client *ApnsClient) KeepAlivePoolStart() {
	client.KeepAlivePoolStop()
	client.keepAliveMu.Lock()
	client.keepAliveTicker = time.NewTicker(5 * time.Minute)
	client.keepAliveDone = make(chan struct{})
	ticker := client.keepAliveTicker
	done := client.keepAliveDone
	client.keepAliveMu.Unlock()

	go func() {
		for {
			select {
			case <-ticker.C:
				client.keepAlive()
			case <-done:
				return
			}
		}
	}()
}

func (client *ApnsClient) KeepAlivePoolStop() {
	client.keepAliveMu.Lock()
	defer client.keepAliveMu.Unlock()
	if client.keepAliveTicker != nil {
		client.keepAliveTicker.Stop()
		client.keepAliveTicker = nil
	}
	if client.keepAliveDone != nil {
		close(client.keepAliveDone)
		client.keepAliveDone = nil
	}
}
func (client *ApnsClient) setState(state byte) {
	var Fields = map[int][]byte{}
	var x [4]byte
	binary.BigEndian.PutUint32(x[:], 0x7fffffff)
	Fields[2] = x[:]

	Fields[1] = []byte{state}
	var apnsPacket = ApnsPacket{
		Id:     APNSPayloadState,
		Fields: Fields,
	}
	client.send(&apnsPacket)
}
func (client *ApnsClient) dataHandler() {
	conn := client.conn
	if conn == nil {
		return
	}
	buf := make([]byte, 4096)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			client.receiveBuffer.Write(buf[:n])
			client.receiveHandler()
		}
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			if !errors.Is(err, io.EOF) {
				fmt.Printf("APNS connection read error: %v\n", err)
			}
			return
		}
	}
}

func getRandomCourierHost() (string, error) {
	//return "windows.courier.push.apple.com:5223", nil
	return "1-courier.push.apple.com:5223", nil
}
