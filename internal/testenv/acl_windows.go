package testenv

import (
	"testing"

	"golang.org/x/sys/windows"
)

// DenyNewFiles makes dir refuse new files, for testing what happens when
// a folder can't be written. The returned func, also run when the test
// ends, lets files in again.
func DenyNewFiles(t testing.TB, dir string) (allow func()) {
	t.Helper()
	set := func(sddl string) error {
		sd, err := windows.SecurityDescriptorFromString(sddl)
		if err != nil {
			return err
		}
		dacl, _, err := sd.DACL()
		if err != nil {
			return err
		}
		return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
	}
	if err := set("D:P(D;;0x2;;;WD)(A;OICI;FA;;;WD)"); err != nil { // deny FILE_ADD_FILE to Everyone
		t.Fatal(err)
	}
	allowed := false
	allow = func() {
		if !allowed {
			allowed = true
			if err := set("D:P(A;OICI;FA;;;WD)"); err != nil {
				t.Error(err)
			}
		}
	}
	t.Cleanup(allow)
	return allow
}
