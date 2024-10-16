// SPDX-License-Identifier: AGPL-3.0-or-later
package fabricate

import "fmt"

type StringArray []string

func (s *StringArray) String() string {
	return fmt.Sprint(*s)
}

func (s *StringArray) Set(v string) error {
	*s = append(*s, v)
	return nil
}
