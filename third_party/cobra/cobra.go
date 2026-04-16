package cobra

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

type PositionalArgs func(cmd *Command, args []string) error

func ExactArgs(n int) PositionalArgs {
	return func(cmd *Command, args []string) error {
		if len(args) != n {
			return fmt.Errorf("expected %d args", n)
		}
		return nil
	}
}
func MaximumNArgs(n int) PositionalArgs {
	return func(cmd *Command, args []string) error {
		if len(args) > n {
			return fmt.Errorf("expected at most %d args", n)
		}
		return nil
	}
}

type Command struct {
	Use, Short, Version string
	RunE                func(cmd *Command, args []string) error
	Args                PositionalArgs
	children            []*Command
	parent              *Command
	flags               FlagSet
	persistent          FlagSet
}

func (c *Command) AddCommand(cmds ...*Command) {
	for _, x := range cmds {
		x.parent = c
		c.children = append(c.children, x)
	}
}
func (c *Command) Flags() *FlagSet                    { return &c.flags }
func (c *Command) PersistentFlags() *FlagSet          { return &c.persistent }
func (c *Command) MarkFlagRequired(name string) error { c.flags.required[name] = true; return nil }

func (c *Command) Execute() error { return c.execute(os.Args[1:]) }

func (c *Command) execute(args []string) error {
	if len(args) > 0 {
		for _, ch := range c.children {
			name := strings.Fields(ch.Use)[0]
			if args[0] == name {
				ch.flags.inherit(c.persistent)
				return ch.execute(args[1:])
			}
		}
	}
	rest, err := c.flags.parse(args)
	if err != nil {
		return err
	}
	if err := c.flags.checkRequired(); err != nil {
		return err
	}
	if c.Args != nil {
		if err := c.Args(c, rest); err != nil {
			return err
		}
	}
	if c.RunE != nil {
		return c.RunE(c, rest)
	}
	if len(c.children) > 0 {
		return errors.New("missing subcommand")
	}
	return nil
}

type FlagSet struct {
	stringVars map[string]*string
	boolVars   map[string]*bool
	required   map[string]bool
	stringVals map[string]string
	boolVals   map[string]bool
}

func (f *FlagSet) init() {
	if f.stringVars == nil {
		f.stringVars = map[string]*string{}
		f.boolVars = map[string]*bool{}
		f.required = map[string]bool{}
		f.stringVals = map[string]string{}
		f.boolVals = map[string]bool{}
	}
}
func (f *FlagSet) inherit(p FlagSet) {
	f.init()
	for k, v := range p.stringVars {
		f.stringVars[k] = v
	}
	for k, v := range p.boolVars {
		f.boolVars[k] = v
	}
}
func (f *FlagSet) StringVar(p *string, name, val, usage string) {
	f.init()
	*p = val
	f.stringVars[name] = p
	f.stringVals[name] = val
	_ = usage
}
func (f *FlagSet) BoolVar(p *bool, name string, val bool, usage string) {
	f.init()
	*p = val
	f.boolVars[name] = p
	f.boolVals[name] = val
	_ = usage
}
func (f *FlagSet) String(name, val, usage string) {
	f.init()
	v := val
	f.stringVars[name] = &v
	f.stringVals[name] = val
	_ = usage
}
func (f *FlagSet) Bool(name string, val bool, usage string) {
	f.init()
	v := val
	f.boolVars[name] = &v
	f.boolVals[name] = val
	_ = usage
}
func (f *FlagSet) GetString(name string) (string, error) {
	f.init()
	v, ok := f.stringVars[name]
	if !ok {
		return "", fmt.Errorf("unknown flag")
	}
	return *v, nil
}
func (f *FlagSet) GetBool(name string) (bool, error) {
	f.init()
	v, ok := f.boolVars[name]
	if !ok {
		return false, fmt.Errorf("unknown flag")
	}
	return *v, nil
}
func (f *FlagSet) parse(args []string) ([]string, error) {
	f.init()
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			rest = append(rest, a)
			continue
		}
		k := strings.TrimPrefix(a, "--")
		if bp, ok := f.boolVars[k]; ok {
			*bp = true
			f.boolVals[k] = true
			continue
		}
		if sp, ok := f.stringVars[k]; ok {
			if i+1 >= len(args) {
				return nil, fmt.Errorf("flag --%s needs value", k)
			}
			i++
			*sp = args[i]
			f.stringVals[k] = args[i]
			continue
		}
		return nil, fmt.Errorf("unknown flag --%s", k)
	}
	return rest, nil
}
func (f *FlagSet) checkRequired() error {
	for k := range f.required {
		if v, ok := f.stringVals[k]; !ok || v == "" {
			return fmt.Errorf("required flag --%s not set", k)
		}
	}
	return nil
}
