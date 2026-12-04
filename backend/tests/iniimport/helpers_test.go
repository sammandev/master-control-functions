package iniimport_test

import "fmt"

func executableLine(device, function string) string {
	return fmt.Sprintf(`STEP = "%s|%s|NULL|NULL|100|NEXT|FAIL"`, device, function)
}
