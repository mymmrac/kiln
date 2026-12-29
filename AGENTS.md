# Kiln

Kiln is an automation tool that runs Go "scripts".

It's just takes `.kl` files and transforms them into working Go files inside temporary project and then runs them.

Kiln file is just content of `main` func in generated code with custom operators replaces with calls to regular Go
functions, imports moved to top-level.

Example:

```kiln
import (
    "fmt"
    "strings"
)

ls := >_ ls /etc
>@ echo "Number of files in /etc: {{ len(strings.Fields(ls)) }}"
```

Transformed into:

```go
package main

import (
	"fmt"
	"github.com/mymmrac/kiln/pkg/kiln"
	"strings"
)

var _ = fmt.Sprint
var _ = kiln.RunCmd

func main() {
	defer kiln.HandleExit()

	ls := kiln.MustRunCmdWithOutput(" ls /etc")
	kiln.MustRunCmdWithStdoutStderr(" echo \"Number of files in /etc: " + fmt.Sprint(len(strings.Fields(ls))) + "\"")
}
```
