# :bricks: Kiln

Kiln is an automation tool that runs Go "scripts".

The idea is that you can write scripts in Go with convenience of first-class shell built-in. Kiln provides custom
operators that allows you to invoke shell commands with convenience of Bash and use outputs with Go. Also, no need to
setup separate project for each script file, Kiln manages all of that under the hood so you can create single file
scripts with no additional setup.

### :gear: Install

```shell
go install github.com/mymmrac/kiln@latest
```

Kiln also comes with `./skills/kiln-script`, use it with AI agents to write scripts.

## :jigsaw: Usage

Kiln (extension .kl) files are really just simple Go files with few custom behaviors and operators:

1. Everything inside Kiln file is put into `main` function of resulting Go program.
2. All `import` statements (regardless of location) are deduplicated and moved to top level of the file.
3. Special shell operators (like `>_` or `>@`) translated to shell calls, more on this below.

To request a specific version of a dependency, append `@version` to its import path, for example
`import "example.com/module@v1.2.3"` or `module "example.com/module@v1.2.3"` in a grouped import. Kiln
removes the version suffix from the generated Go import and runs `go get` for the requested package
before `go mod tidy`; Go's normal module version selection rules apply. Imports without a version
suffix keep the usual `go mod tidy` dependency resolution behavior.

### :heavy_division_sign: Operators

Custom operators allows translating single line of code into Go code that would actually preform shell call.

For example:

```kiln
ls := >_ ls "/etc"
```

Would be translated into (pre-sudo code):

```go
ls := kiln.Run("ls \"/etc\"")
```

Supported operators:

- `>_` - `func(string) string` performs shell call and returns output (stdout and stderr combined) as string
- `>_!` - `func(string) (string, error)` same as above, but returns error instead of exiting
- `>@` - `func(string)` - performs shell call and prints stdout and stderr into respective outputs
- `>@!` - `func(string) error` same as above, but returns error instead of exiting

All operator operands end at a newline by default. End an operand line with `\` to continue it on the next physical
line;
the backslash and line break are removed. An even number of trailing backslashes does not continue the operand. To end
an
operand inline and continue with Go code on the same line, use `_<`:

```kiln
import "fmt"
result := >_ printf hi \
there _<; fmt.Println(result)
```

Operands also support injecting Go expressions that produce strings using `{{` and `}}` tags, for example:

```kiln
folder := "/etc"
import "strconv"
ls := >_ ls {{ strconv.Quote(folder) }} "/bin"
```

Would produce:

```go
import "strconv"
// ...
folder := "/etc"
ls := kiln.Run("ls" + strconv.Quote(folder) + "\"/bin\"")
```

Prefix `{{` or `}}` with `\` to include the delimiter literally. The escape also works inside a Go expression:

```kiln
result := >_ printf \{{literal\}} {{ "\{{value\}}" }}
```

> Note: Noice that in Kiln file `import` is not at the top of the file, this is allowed.

## :closed_lock_with_key: License

Kiln is distributed under [MIT licence](LICENSE).
