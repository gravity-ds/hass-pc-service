package collect

import "testing"

func TestIsSystemExecutable(t *testing.T) {
	root := `C:\Windows`
	cases := []struct {
		exe     string
		ignored bool
	}{
		{`C:\Windows\System32\notepad.exe`, true},
		{`C:\Windows\SysWOW64\regedit.exe`, true},
		{`C:\Windows\SystemApps\ShellExperienceHost_cw5n1h2txyewy\ShellExperienceHost.exe`, true},
		{`C:\Windows\TextInputHost.exe`, true},
		{`C:\Windows\explorer.exe`, false},
		{`C:\Program Files\Google\Chrome\Application\chrome.exe`, false},
	}
	for _, testCase := range cases {
		if got := isSystemExecutable(testCase.exe, root); got != testCase.ignored {
			t.Errorf("%q: got %v, want %v", testCase.exe, got, testCase.ignored)
		}
	}
}
