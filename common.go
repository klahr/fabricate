// SPDX-License-Identifier: AGPL-3.0-or-later
package fabricate

import (
	"os"
	"time"

	"golang.org/x/exp/rand"
)

func GetRandomString(n int) string {
	const letterBytes = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	var result = make([]byte, n)

	rand.Seed(uint64(time.Now().Unix()))

	for i := 0; i < n; i++ {
		result[i] = letterBytes[rand.Intn(len(letterBytes))]
	}

	return string(result)
}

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
