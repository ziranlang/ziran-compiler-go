package syntax

// Simplify expands bounded repetitions into x(x(x...)?)? chains. Compile
// their prefixes left to right and patch the optional branches inside out,
// preserving the toolchain's instruction order without two calls per copy
// on the fiber's fixed-size shadow stack.
func (c *compiler) compile(re *Regexp) frag {
	if re.Op == OpQuest && re.Sub[0].Op == OpConcat {
		return c.compileOptionalChain(re)
	}
	return c.compileNode(re)
}

func (c *compiler) compileOptionalChain(re *Regexp) frag {
	type prefix struct {
		part frag
		lazy bool
	}
	var pending []prefix
	for {
		seq := re.Sub[0]
		if seq.Op != OpConcat || len(seq.Sub) != 2 || seq.Sub[1].Op != OpQuest {
			break
		}
		pending = append(pending, prefix{c.compile(seq.Sub[0]), re.Flags&NonGreedy != 0})
		re = seq.Sub[1]
	}
	f := c.compileNode(re)
	for i := len(pending) - 1; i >= 0; i-- {
		f = c.quest(c.cat(pending[i].part, f), pending[i].lazy)
	}
	return f
}
