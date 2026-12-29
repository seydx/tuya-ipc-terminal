package rtsp

import (
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"tuya-ipc-terminal/pkg/storage"

	"github.com/pion/rtp"
)

func TestForwardAudioPacketRewritesPayloadAndPCMByteOrder(t *testing.T) {
	listener, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	forwarder := NewRTPForwarder()
	forwarder.audioPayloadType.Store(97)
	if err := forwarder.AddUDPClient("client", 0, listener.LocalAddr().(*net.UDPAddr).Port); err != nil {
		t.Fatal(err)
	}
	defer forwarder.RemoveClient("client")

	packet := &rtp.Packet{
		Header:  rtp.Header{Version: 2, PayloadType: 101, SequenceNumber: 1, Timestamp: 1, SSRC: 1},
		Payload: []byte{0x01, 0x02, 0x03, 0x04},
	}
	forwarder.ForwardAudioPacket(packet)

	if err := listener.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 1500)
	n, _, err := listener.ReadFromUDP(buf)
	if err != nil {
		t.Fatal(err)
	}

	var got rtp.Packet
	if err := got.Unmarshal(buf[:n]); err != nil {
		t.Fatal(err)
	}
	if got.PayloadType != 97 {
		t.Fatalf("payload type = %d, want 97", got.PayloadType)
	}
	wantPayload := []byte{0x02, 0x01, 0x04, 0x03}
	if string(got.Payload) != string(wantPayload) {
		t.Fatalf("payload = %v, want %v", got.Payload, wantPayload)
	}
	if string(packet.Payload) != string([]byte{0x01, 0x02, 0x03, 0x04}) {
		t.Fatalf("original packet payload was modified: %v", packet.Payload)
	}
}

func TestForwardAudioPacketKeepsPayloadForPCMU(t *testing.T) {
	listener, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	forwarder := NewRTPForwarder()
	forwarder.audioPayloadType.Store(0)
	if err := forwarder.AddUDPClient("client", 0, listener.LocalAddr().(*net.UDPAddr).Port); err != nil {
		t.Fatal(err)
	}
	defer forwarder.RemoveClient("client")

	packet := &rtp.Packet{
		Header:  rtp.Header{Version: 2, PayloadType: 105, SequenceNumber: 1, Timestamp: 1, SSRC: 1},
		Payload: []byte{0x01, 0x02, 0x03, 0x04},
	}
	forwarder.ForwardAudioPacket(packet)

	if err := listener.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 1500)
	n, _, err := listener.ReadFromUDP(buf)
	if err != nil {
		t.Fatal(err)
	}

	var got rtp.Packet
	if err := got.Unmarshal(buf[:n]); err != nil {
		t.Fatal(err)
	}
	if got.PayloadType != 0 {
		t.Fatalf("payload type = %d, want 0", got.PayloadType)
	}
	wantPayload := []byte{0x01, 0x02, 0x03, 0x04}
	if string(got.Payload) != string(wantPayload) {
		t.Fatalf("payload = %v, want %v", got.Payload, wantPayload)
	}
}

func TestGenerateSDPAdvertisesAudioCodec(t *testing.T) {
	tests := []struct {
		name          string
		codecType     int
		wantMediaLine string
		wantRTPMap    string
	}{
		{name: "PCM", codecType: 101, wantMediaLine: "m=audio 0 RTP/AVP 97", wantRTPMap: "a=rtpmap:97 L16/8000/1"},
		{name: "PCMU", codecType: 105, wantMediaLine: "m=audio 0 RTP/AVP 0", wantRTPMap: "a=rtpmap:0 PCMU/8000"},
		{name: "PCMA", codecType: 106, wantMediaLine: "m=audio 0 RTP/AVP 8", wantRTPMap: "a=rtpmap:8 PCMA/8000"},
	}

	server := NewRTSPServer(0, nil)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			camera := &storage.CameraInfo{
				Skill: `{"audios":[{"codecType":` + strconv.Itoa(tt.codecType) + `}]}`,
			}
			sdp := server.generateSDP(camera, "rtsp://127.0.0.1:8554/cam")
			if !strings.Contains(sdp, tt.wantMediaLine+"\r\n") {
				t.Errorf("SDP missing %q:\n%s", tt.wantMediaLine, sdp)
			}
			if !strings.Contains(sdp, tt.wantRTPMap+"\r\n") {
				t.Errorf("SDP missing %q:\n%s", tt.wantRTPMap, sdp)
			}
		})
	}
}
