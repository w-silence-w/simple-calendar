//go:build windows

package timesync

import (
	"strings"
	"testing"
)

func TestBuildAutoNTPTaskXMLAndUTF16(t *testing.T) {
	xmlCN := BuildAutoNTPTaskXML(`c:\Users\Silence\Documents\简历\简单日历.exe`)
	for _, want := range []string{
		`encoding="UTF-16"`,
		`c:\Users\Silence\Documents\简历\简单日历.exe`,
		`<Arguments>--auto-sync-time</Arguments>`,
		`EventID=10000`,
		`Microsoft-Windows-Power-Troubleshooter`,
		`<Interval>PT6H</Interval>`,
		`<UserId>S-1-5-18</UserId>`,
	} {
		if !strings.Contains(xmlCN, want) {
			t.Fatalf("XML missing %q", want)
		}
	}

	xmlSpace := BuildAutoNTPTaskXML(`C:\Program Files\Simple & Cal\简单日历.exe`)
	if !strings.Contains(xmlSpace, `&quot;C:\Program Files\Simple &amp; Cal\简单日历.exe&quot;`) {
		t.Fatalf("expected quoted and XML-escaped command path, got:\n%s", xmlSpace)
	}

	bom := EncodeUTF16LEBOM(xmlCN)
	if len(bom) < 4 || bom[0] != 0xFF || bom[1] != 0xFE {
		t.Fatalf("expected UTF-16LE BOM prefix, got %v", bom[:min(4, len(bom))])
	}
}

func TestIsElevatedReadOnly(t *testing.T) {
	t.Logf("IsElevated=%v AutoTaskInstalled=%v", IsElevated(), IsAutoNTPTaskInstalled())
}
