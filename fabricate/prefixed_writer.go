// SPDX-License-Identifier: AGPL-3.0-or-later
package fabricate

import (
	"fmt"
	"io"
	"strings"
)

type PrefixedWriter struct {
	writer io.Writer
	prefix string
}

func (p *PrefixedWriter) Write(data []byte) (int, error) {
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		if len(line) > 0 {
			_, err := fmt.Fprintf(p.writer, "%s%s\n", p.prefix, cleanUpString(line))
			if err != nil {
				return 0, err
			}
		}
	}
	return len(data), nil
}
