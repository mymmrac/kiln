---
name: kiln-script
description: Use whenever the user wants to write, edit, or troubleshoot a Kiln `.kl` script.
---

# Write Kiln scripts

Write the requested script as a `.kl` file unless the user asks for another format. Keep the script focused on the
requested task and use Kiln's built-in `kiln` package for helpers.

## How Kiln works

Kiln turns a `.kl` file into a temporary Go program and runs it. It places the file's contents inside `main` func, moves
and deduplicates imports to the top, and translates shell operators into calls to `kiln` helpers. Kiln adds its own
package import and exit handling.

## Shell operators

Use the operator that matches how the script handles command output and errors:

- `>_`: run a command, return combined stdout and stderr as a string, and exit the script on error.
- `>_!`: return combined stdout and stderr plus an error; do not exit automatically.
- `>@`: stream stdout and stderr to their respective standard streams, and exit the script on error.
- `>@!`: stream stdout and stderr, and return an error without exiting automatically.

An operand ends at a newline. End a physical line with an odd number of trailing backslashes to continue the operand;
Kiln removes one backslash and the line break. Use `_<` to end an operand before the newline and continue with Go code
on the same line.

Use `{{ expression }}` to insert a Go expression's string representation into an operand. Prefix `{{` or `}}` with `\`
to write the delimiter literally. Quote dynamic shell arguments with `kiln.SQ` inside the expression. All expressions
are passed to `fmt.Sprint` so no need to explicitly convert them to strings.

```kiln
import (
	"fmt"
	"strings"
)

name := strings.TrimSpace(" Kiln ")
message := >_ printf 'Hello, %s\n' {{ kiln.SQ(name) }}
fmt.Println(message)
```

## Find helper APIs

Run these commands from the Kiln module or another Go module that can resolve the Kiln package:

```shell
go doc github.com/mymmrac/kiln/pkg/kiln
go doc github.com/mymmrac/kiln/pkg/kiln.Input
```

The first command lists the package's exported helpers and types. Replace `Input` with a symbol name to inspect its
signature and documentation. Check the relevant helper before relying on its arguments or error behavior.
