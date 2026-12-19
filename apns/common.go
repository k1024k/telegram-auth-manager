package apns

const (
	APNSPayloadKeepAliveSend  = 0x0c
	APNSPayloadKeepAliveAck   = 0x0d
	APNSPayloadConnect        = 7
	APNSPayloadReady          = 8
	APNSPayloadFilter         = 9
	APNSPayloadNotification   = 0xa
	APNSPayloadAck            = 0xb
	APNSPayloadState          = 0x14
	APNSPayloadPubSub         = 0x1d
	APNSPayloadPubSubResponse = 0x20
	APNSPayloadNoStorage      = 0xe
	APNSPayloadGetToken       = 0x11
	APNSPayloadTokenResponse  = 0x12
)

// Define constants for Push Types
const (
	PushTypeNone         = 0
	PushTypeComplication = 1
	PushTypeVoIP         = 2
	PushTypeBackground   = 4
	PushTypeAlert        = 8
	PushTypeFileProvider = 0x10
	PushTypeMDM          = 0x20
)
