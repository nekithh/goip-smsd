package storage

// InboundSMS matches the legacy Python spool/DB row shape.
type InboundSMS struct {
	Recvid       string  `json:"recvid"`
	GoipID       string  `json:"goip_id"`
	ClientID     string  `json:"client_id"`
	GSMChannelID *int    `json:"gsm_channel_id,omitempty"`
	Srcnum       *string `json:"srcnum,omitempty"`
	Msg          *string `json:"msg,omitempty"`
	ReceivedAt   string  `json:"received_at"`
	Raw          string  `json:"raw"`
}
