package changeset

// maxSteps bounds the comparison of one file, about a second of work. The cost
// is the file length times the number of changed lines, so only a large rewrite
// of a large file reaches it.
var maxSteps = 1 << 28

// edits lists every line of both sides, prefixed " ", "-" or "+", keeping the
// most lines common (Myers, "An O(ND) Difference Algorithm", the linear space
// form). Past maxSteps it gives up: every old line removed, every new one added,
// and complete is false.
func edits(a, b []string) (ops []string, complete bool) {
	m := myers{a: a, b: b, vf: make([]int, len(a)+len(b)+3), vb: make([]int, len(a)+len(b)+3), steps: maxSteps}
	if !m.diff(0, len(a), 0, len(b)) {
		ops = make([]string, 0, len(a)+len(b))
		for _, l := range a {
			ops = append(ops, "-"+l)
		}
		for _, l := range b {
			ops = append(ops, "+"+l)
		}
		return ops, false
	}
	return grouped(m.ops), true
}

// grouped puts the removed lines of each changed block before the added ones.
func grouped(ops []string) []string {
	out := make([]string, 0, len(ops))
	var added []string
	for _, o := range ops {
		switch o[0] {
		case '+':
			added = append(added, o)
			continue
		case ' ':
			out, added = append(out, added...), added[:0]
		}
		out = append(out, o)
	}
	return append(out, added...)
}

type myers struct {
	a, b   []string
	vf, vb []int
	steps  int
	ops    []string
}

func (m *myers) emit(prefix string, lines []string) {
	for _, l := range lines {
		m.ops = append(m.ops, prefix+l)
	}
}

// diff appends the edits from a[a0:a1] to b[b0:b1].
func (m *myers) diff(a0, a1, b0, b1 int) bool {
	for a0 < a1 && b0 < b1 && m.a[a0] == m.b[b0] {
		m.emit(" ", m.a[a0:a0+1])
		a0, b0 = a0+1, b0+1
	}
	end := a1
	for a0 < a1 && b0 < b1 && m.a[a1-1] == m.b[b1-1] {
		a1, b1 = a1-1, b1-1
	}
	switch {
	case a0 == a1:
		m.emit("+", m.b[b0:b1])
	case b0 == b1:
		m.emit("-", m.a[a0:a1])
	default:
		x, y, u, v, ok := m.middle(m.a[a0:a1], m.b[b0:b1])
		if !ok || !m.diff(a0, a0+x, b0, b0+y) {
			return false
		}
		m.emit(" ", m.a[a0+x:a0+u])
		if !m.diff(a0+u, a1, b0+v, b1) {
			return false
		}
	}
	m.emit(" ", m.a[a1:end])
	return true
}

// middle finds a run of common lines, from (x,y) to (u,v), in the middle of a
// shortest edit path, searching from both ends.
func (m *myers) middle(a, b []string) (x, y, u, v int, ok bool) {
	n, k0 := len(a), len(a)-len(b)
	odd := k0&1 != 0
	limit := (len(a) + len(b) + 1) / 2
	off := limit + 1
	vf, vb := m.vf, m.vb
	vf[off+1], vb[off+1] = 0, 0
	// step advances diagonal k by one edit, then along common lines.
	step := func(vs []int, d, k int, same func(x, y int) bool) (int, int) {
		x := 0
		if k == -d || k != d && vs[off+k-1] < vs[off+k+1] {
			x = vs[off+k+1]
		} else {
			x = vs[off+k-1] + 1
		}
		start := x
		for x < n && x-k < len(b) && same(x, x-k) {
			x++
		}
		vs[off+k] = x
		m.steps -= 1 + x - start
		return start, x
	}
	forward := func(x, y int) bool { return a[x] == b[y] }
	backward := func(x, y int) bool { return a[n-1-x] == b[len(b)-1-y] }
	for d := 0; d <= limit && m.steps > 0; d++ {
		for k := -d; k <= d; k += 2 {
			x0, x1 := step(vf, d, k, forward)
			if c := k0 - k; odd && c >= -(d-1) && c <= d-1 && x1+vb[off+c] >= n {
				return x0, x0 - k, x1, x1 - k, true
			}
		}
		for k := -d; k <= d; k += 2 {
			x0, x1 := step(vb, d, k, backward)
			if c := k0 - k; !odd && c >= -d && c <= d && x1+vf[off+c] >= n {
				return n - x1, len(b) - (x1 - k), n - x0, len(b) - (x0 - k), true
			}
		}
	}
	return 0, 0, 0, 0, false
}
