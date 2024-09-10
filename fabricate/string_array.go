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
