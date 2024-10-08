// SPDX-License-Identifier: AGPL-3.0-or-later
package fabricate

import "os"

func ArrayContains(a []string, str string) bool {
	for _, s := range a {
		if s == str {
			return true
		}
	}
	return false
}

func RemoveFromArray(a, b []string) []string {
	t := make(map[string]bool)
	for _, i := range b {
		t[i] = true
	}

	result := []string{}
	for _, i := range a {
		if !t[i] {
			result = append(result, i)
		}
	}

	return result
}

func IsFileExists(filename string) bool {
	_, err := os.Stat(filename)
	return err == nil
}
