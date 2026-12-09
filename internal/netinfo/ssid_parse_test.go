package netinfo

import (
	"errors"
	"testing"
)

func TestParseNetshSSID(t *testing.T) {
	cases := []struct {
		name    string
		out     string
		want    string
		wantErr error
	}{
		{
			name: "plain",
			out:  "There is 1 interface on the system:\r\n\r\n    Name                   : Wi-Fi\r\n    SSID                   : GSBWIFI\r\n    BSSID                  : aa:bb:cc:dd:ee:ff\r\n",
			want: "GSBWIFI",
		},
		{
			name: "bssid comes first",
			out:  "    BSSID                  : aa:bb:cc:dd:ee:ff\r\n    SSID                   : Okul Agi\r\n",
			want: "Okul Agi",
		},
		{
			name:    "empty ssid",
			out:     "    SSID                   : \r\n",
			wantErr: ErrNotConnected,
		},
		{
			name:    "redacted ssid",
			out:     "    SSID                   : <redacted>\r\n",
			wantErr: ErrLocationPermission,
		},
		{
			name:    "no ssid line",
			out:     "There is no wireless interface on the system.\r\n",
			wantErr: ErrNotConnected,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseNetshSSID(tc.out)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("ssid = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseNetworksetup(t *testing.T) {
	cases := []struct {
		name    string
		out     string
		want    string
		wantErr error
	}{
		{name: "connected", out: "Current Wi-Fi Network: GSBWIFI\n", want: "GSBWIFI"},
		{name: "not associated", out: "You are not associated with an AirPort network.\n", wantErr: ErrNotConnected},
		{name: "no colon", out: "networksetup: error\n", wantErr: ErrNotConnected},
		{name: "empty value", out: "Current Wi-Fi Network: \n", wantErr: ErrNotConnected},
		{name: "redacted", out: "Current Wi-Fi Network: <redacted>\n", wantErr: ErrLocationPermission},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseNetworksetup(tc.out)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("ssid = %q, want %q", got, tc.want)
			}
		})
	}
}
