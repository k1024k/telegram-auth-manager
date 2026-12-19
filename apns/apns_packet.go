package apns

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"log"
)

type ApnsPacket struct {
	Id     int
	Fields map[int][]byte
}

func (packet ApnsPacket) Print() {
	log.Printf("Id: %d\n", packet.Id)
	log.Println("Fields:")
	for key, value := range packet.Fields {
		log.Println("key:", key)
		log.Println("value hex:", hex.EncodeToString(value))
	}
}

func DecodePacket(data []byte) (ApnsPacket, error) {
	const minHeaderSize = 5
	if len(data) < minHeaderSize {
		return ApnsPacket{}, errors.New("invalid packet: header too short")
	}
	r := bytes.NewReader(data)
	// 解析包头
	var (
		id         byte
		payloadLen uint32
		packet     ApnsPacket
	)

	// 读取 ID (1 byte)
	if err := binary.Read(r, binary.BigEndian, &id); err != nil {
		return ApnsPacket{}, err
	}
	packet.Id = int(id)

	// 读取 Payload 长度 (4 bytes)
	if err := binary.Read(r, binary.BigEndian, &payloadLen); err != nil {
		return ApnsPacket{}, err
	}

	// 验证数据完整性
	totalExpected := int64(minHeaderSize) + int64(payloadLen)
	if int64(len(data)) < totalExpected {
		return ApnsPacket{}, errors.New("invalid packet: truncated payload")
	}

	// 提取 payload 部分
	payloadData := make([]byte, payloadLen)
	if _, err := io.ReadFull(r, payloadData); err != nil {
		return ApnsPacket{}, err
	}

	// 解析 payload 字段
	packet.Fields = make(map[int][]byte)
	pr := bytes.NewReader(payloadData)

	for pr.Len() > 0 {
		// 读取字段头 (3 bytes)
		var (
			fieldKey    byte
			fieldLen    uint16
			fieldHeader [3]byte
		)

		if _, err := io.ReadFull(pr, fieldHeader[:]); err != nil {
			return ApnsPacket{}, err
		}

		fieldKey = fieldHeader[0]
		fieldLen = binary.BigEndian.Uint16(fieldHeader[1:])

		// 读取字段值
		fieldValue := make([]byte, fieldLen)
		if _, err := io.ReadFull(pr, fieldValue); err != nil {
			return ApnsPacket{}, err
		}

		// 合并重复字段值 (与编码逻辑保持一致)
		key := int(fieldKey)
		if existing, ok := packet.Fields[key]; ok {
			packet.Fields[key] = append(existing, fieldValue...)
		} else {
			packet.Fields[key] = fieldValue
		}
	}

	return packet, nil
}
func EncodePacket(opts ApnsPacket) []byte {
	// 1. 处理字段数据
	var payloadBuf bytes.Buffer
	for key, values := range opts.Fields {
		// 统一处理为切片
		valList := make([][]byte, 0)
		if len(values) > 0 { // 确保至少有一个元素
			valList = append(valList, values)
		}
		for _, val := range valList {
			// 构建字段头 (3 bytes)
			header := make([]byte, 3)
			header[0] = byte(key)                                    // Key (1 byte)
			binary.BigEndian.PutUint16(header[1:], uint16(len(val))) // Length (2 bytes)
			// 拼接字段数据
			payloadBuf.Write(header)
			payloadBuf.Write(val)
		}
	}

	// 2. 构建完整数据包
	finalBuf := bytes.NewBuffer(nil)

	// 包头 (5 bytes)
	packetHeader := make([]byte, 5)
	packetHeader[0] = byte(opts.Id)
	binary.BigEndian.PutUint32(packetHeader[1:], uint32(payloadBuf.Len()))

	finalBuf.Write(packetHeader)
	finalBuf.Write(payloadBuf.Bytes())

	return finalBuf.Bytes()
}
