package obs

import (
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	cases := []struct {
		name, in   string
		gone, kept []string
	}{
		{
			name: "json string values",
			in:   `{"access_token":"EAAB123","password":"hunter2","name":"Asha"}`,
			gone: []string{"EAAB123", "hunter2"},
			kept: []string{`"name":"Asha"`, `"access_token":"[redacted]"`},
		},
		{
			name: "escaped quote inside a secret does not leak the tail",
			in:   `{"client_secret":"ab\"cd-tail","x":1}`,
			gone: []string{"cd-tail"},
			kept: []string{`"x":1`},
		},
		{
			name: "non-string values",
			in:   `{"otp": 482913, "pin": 4321, "is_secret": true, "count": 7}`,
			gone: []string{"482913", "4321", "true"},
			kept: []string{`"count": 7`},
		},
		{
			name: "new exact keys",
			in:   `{"consumer_key":"ck_live_1","code":"AQBx-oauth","key":"k-9","country_code":"IN","keyword":"sale"}`,
			gone: []string{"ck_live_1", "AQBx-oauth", "k-9"},
			kept: []string{`"country_code":"IN"`, `"keyword":"sale"`},
		},
		{
			name: "push subscription (M2)",
			in:   `{"endpoint":"https://fcm.googleapis.com/fcm/send/SECRET-EP","keys":{"p256dh":"BPUBKEY","auth":"AUTHSECRET"},"device_label":"Android"}`,
			gone: []string{"SECRET-EP", "BPUBKEY", "AUTHSECRET", "fcm.googleapis.com"},
			kept: []string{`"device_label":"Android"`},
		},
		{
			name: "push subscription keys alone",
			in:   `{"p256dh":"BPUBKEY","auth":"AUTHSECRET","author":"Asha"}`,
			gone: []string{"BPUBKEY", "AUTHSECRET"},
			kept: []string{`"author":"Asha"`},
		},
		{
			name: "json nested inside a json string",
			in:   `{"payload":"{\"api_key\":\"sk-live-9\",\"otp\":123456,\"ok\":\"yes\"}"}`,
			gone: []string{"sk-live-9", "123456"},
			kept: []string{`\"ok\":\"yes\"`},
		},
		{
			name: "form urlencoded",
			in:   `grant_type=x&client_secret=s3cr3t&code=AUTHCODE&consumer_key=ck_1&state=ok`,
			gone: []string{"s3cr3t", "AUTHCODE", "ck_1"},
			kept: []string{"state=ok", "grant_type=x"},
		},
		{
			name: "phone numbers keep the last 4",
			in:   `{"from":"919876543210","to":"+14155550123","alt":"9876501234","ts":"1733900000","id":"1234567890123456"}`,
			gone: []string{"919876543210", "+14155550123", "9876501234"},
			kept: []string{"3210", "0123", "1234", `"ts":"1733900000"`, "1234567890123456"},
		},
		{
			name: "array and object values under sensitive keys",
			in:   `{"tokens":["tok-a","tok-b"],"credentials":{"user":"u1","secret":"s-9","nested":[1,{"x":"]"}]},"api_keys":[],"name":"Asha","tags":["vip"]}`,
			gone: []string{"tok-a", "tok-b", "u1", "s-9", `"x"`},
			kept: []string{`"tokens":"[redacted]"`, `"credentials":"[redacted]"`, `"api_keys":"[redacted]"`, `"name":"Asha"`, `"tags":["vip"]`},
		},
		{
			name: "container under a sensitive key inside a json string",
			in:   `{"payload":"{\"access_tokens\":[\"t-1\",\"t-2\"],\"ok\":\"yes\"}"}`,
			gone: []string{"t-1", "t-2"},
			kept: []string{`\"ok\":\"yes\"`},
		},
		{
			name: "unbalanced container is redacted to the end",
			in:   `{"secret":{"a":"leak-1"`,
			gone: []string{"leak-1"},
		},
		{
			name: "phones with spaces or hyphens",
			in:   `{"a":"+91 98765 43210","b":"98765-43210","c":"+1 415 555 0123","d":"order 12 items","e":"2026-12-11"}`,
			gone: []string{"98765 4", "98765-4", "415 555"},
			kept: []string{"3210", "0123", "order 12 items", "2026-12-11"},
		},
		{
			name: "two numbers side by side: the phone is still masked",
			in:   `qty 2 9876543210 sent`,
			gone: []string{"9876543210"},
			kept: []string{"qty 2 ", "3210 sent"},
		},
		{
			name: "audit round 3: containers",
			in:   `{"webhook_token":["arr1","arr2"],"tokens":[{"v":"T1"},"T2"],"secret":["a]b","SEC_AFTER_BRACKET"],"Password" : [ "P1" ],"key":{"id":"rzp"},"after":"keep"}`,
			gone: []string{"arr1", "arr2", "T1", "T2", "SEC_AFTER_BRACKET", "P1", "rzp"},
			kept: []string{`"after":"keep"`},
		},
		{
			name: "audit round 3: escaped json with a bracket inside a string",
			in:   `{"data":"{\"token\":[\"x]ESC_LEAK\"],\"keep\":1}"}`,
			gone: []string{"ESC_LEAK"},
			kept: []string{`\"keep\":1`},
		},
		{
			name: "audit round 3: escaped json, inner escaped quote and bracket",
			in:   `{"data":"{\"secret\":[\"a\\\"]b LEAK2\"],\"keep\":1}"}`,
			gone: []string{"LEAK2"},
			kept: []string{`\"keep\":1`},
		},
		{
			name: "audit round 3: escaped json, nested objects",
			in:   `{"data":"{\"tokens\":[\"ESC1\",\"ESC2\"],\"credential\":{\"k\":\"ESC3\"},\"keep\":1}"}`,
			gone: []string{"ESC1", "ESC2", "ESC3"},
			kept: []string{`\"keep\":1`},
		},
		{
			name: "audit round 3: phone shapes",
			in:   `098765 43210 | 0 98765 43210 | 98765  43210 | (987) 654-3210 | 98765.43210 | +91 (98765) 43210 | 9876 543 210`,
			gone: []string{"98765", "987)", "654-"},
			kept: []string{"(***) ***-3210", "+** (*****) *3210"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Redact(c.in)
			for _, g := range c.gone {
				if strings.Contains(got, g) {
					t.Errorf("%q still in %s", g, got)
				}
			}
			for _, k := range c.kept {
				if !strings.Contains(got, k) {
					t.Errorf("%q missing from %s", k, got)
				}
			}
		})
	}
}
