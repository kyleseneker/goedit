package editor

import (
	"strings"
	"testing"

	"github.com/kyleseneker/goedit/internal/buffer"
	"github.com/kyleseneker/goedit/internal/text"
)

// layoutTest is code that is laid out as it should be.
type layoutTest struct{ name, lang, code string }

// strip takes the indentation away, and moves comments along.
func strip(v *View) {
	moved := 0
	for n := range v.Len() {
		comment, str := v.colors.Inside(n)
		in := text.Indent(v.Line(n))
		if !comment {
			moved = len(in)
		}
		if !str {
			v.Replace(buffer.Pos{Line: n}, buffer.Pos{Line: n, Col: min(moved, len(in))}, "")
		}
	}
}

// runLayouts checks that "=" leaves each piece of code as it is, and, if it is
// to be restored, that it can do without the indentation.
func runLayouts(t *testing.T, restore bool, tests []layoutTest) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.lang+" "+tt.name, func(t *testing.T) {
			e := inLanguage(t, tt.lang, "|"+strings.TrimPrefix(tt.code, "\n"))
			want := string(e.View().Bytes())
			typeKeys(e, "gg=G")
			if got := string(e.View().Bytes()); got != want {
				t.Errorf("changed to\n%s\nfrom\n%s", got, want)
			}
			if !restore {
				return
			}
			strip(e.View())
			if typeKeys(e, "gg=G"); string(e.View().Bytes()) != want {
				t.Errorf("restored\n%s\nas\n%s", want, e.View().Bytes())
			}
		})
	}
}

// These are laid out the way that each language's formatter does it.
func TestLayouts(t *testing.T) {
	runLayouts(t, true, []layoutTest{
		{"blocks", "go", `
package a

import (
	"b"
)

// f is a function.
func f(a, b int) (c string, err error) {
	if a := b; a != nil {
		return a,
			b
	} else if x {
		for i := range 5 {
			f(i)
		}
	}
	go func() {
		defer a()
	}()
	return
}
`},
		{"statements over several lines", "go", `
func f() {
	a := b +
		c +
		d
	if a &&
		b {
		c()
	}
	a.
		b().
		c(d,
			e,
		)
	f(func() {
		a()
	}, b)
	x := []T{
		{1, 2},
		{
			3,
			4,
		}, {
			5,
		},
	}
	y := T{a: b,
		c: d}
	return a, b, func() {
		c()
	}
}
`},
		{"labels and cases", "go", `
func f() {
	// first
loop:
	for {
		switch a {
		case 1,
			2:
			b()
		case 3: // c
			// d
			break loop
		// e
		default:
			c()
		}
		select {
		case <-a:
		case b := <-c:
			d()
		}
	}
	// done
}
`},
		{"items", "rust", `
use a::{
    b, c,
    d,
};

impl<T> A for B<T>
where
    T: C + D,
    B: E,
{
    fn f(&self) -> Result<(), E> {
        let x = match y {
            A | B => 1,
            C { a, b } if a > b => {
                2
            }
            D
            | E => 3,
            Some(long)
                if long > 1 =>
            {
                4
            }
        };
        Ok(())
    }
}

impl VeryLongTraitName
    for VeryLongTypeName
{
    const A: usize = 1;
}
`},
		{"chains", "rust", `
fn f() {
    let a = b
        .c()
        .d(|x| {
            x + 1
        })
        .e()?;
    let g = h(
        a,
        b,
    )
    .i()
    .j();
    let s = a
        && b
            .c()
            .d()
        && e;
    let t: HashMap<
        String,
        Vec<u8>,
    > = x;
    if a
        .b()
    {
        c();
    } else if d
        .e()
    {
        f();
    }
    let r = r#"
  a "quoted" {
"#;
    a?;
    let v: u8 =
        1;
}
`},
		{"macros", "rust", `
macro_rules! m {
    (
        $(a),*
        $b
    ) => {
        c
    };
}
`},
		{"functions", "javascript", `
import {
  a,
  b,
} from 'c'

export function f(a, b) {
  const x = a
    .b()
    .c((d) => {
      return d + 1
    })
    .e()
  if (a) return
  if (
    a ||
    b
  ) {
    c()
  } else {
    d()
  }
  const y =
    a.b +
    c
  let p = 1,
    q = 2
  return {
    a: b,
    c: [
      1,
      2,
    ],
    d:
      e,
  }
}
`},
		{"choices", "javascript", `
const a = b
  ? {
      c: 1,
    }
  : d
const e =
  f === 1
    ? 'one'
    : f === 2
      ? 'two'
      : 'more'
const g = (h) =>
  h(
    () =>
      i,
  )
switch (a) {
  case 1:
  case 2:
    b()
    break
  // why
  default: {
    c()
  }
}
`},
		{"types", "javascript", `
type A =
  | 'a'
  | 'b'
type B =
  | {
      a: string
    }
  | {
      b: number
    }
type C = Record<
  string,
  number
>
type D = {
  a: E<
    F
  >
}
f(
  a<
    b
)
interface D
  extends E<F> {
  a?: string
}
`},
		{"without brackets", "javascript", `
if (a)
  b()
else if (c)
  if (d)
    e()
  else
    f()
else
  g()
for (const a of b)
  for (const c of d)
    e()
do
  a()
while (b);
do {
  a()
} while (b)
while (x) y()
while (
  x
)
  y()
`},
		{"templates", "javascript", "\nf(`\n    a ${b}\n  `, {\n  c: 1,\n})\nif (a) {\n  b(`${c ? `d${e}` : '{'}`)\n}\n"},
		{"members", "java", `
public class A extends B
    implements C {
    private int a = 1;

    @Override
    public void f(int a, int b)
        throws E {
        for (int i = 0; i < 1; i++)
            g();
        try {
            h();
        } catch (E e) {
            i();
        } finally {
            j();
        }
        switch (a) {
            case 1 -> b();
            default -> {
                c();
            }
        }
    }

    enum F {
        G,
        H
    }
}
`},
		{"functions", "c", `
#include <a.h>
#pragma omp

static int
f(int a, char *b)
{
	if (a)
		return 1;
	else if (b)
		while (c)
			d();
	else
		e();
	if (a)
	{
		b();
	}
	do {
		g();
	} while (h);
	int x[] = {
		1, 2,
		3
	};
#if B
	if (a) {
#else
	if (b) {
#endif
		c();
	}
	return a ? b :
	c;
}

enum e {
	A,
	B,
};
`},
		{"rules", "css", `
@media (min-width: 1px) {
  a,
  b:hover {
    color: red;
    transition:
      a 1s,
      b 2s;
    /* c */
    font: d, e;
  }
}
`},
		{"values", "json", `
{
  "a": [
    1,
    {
      "b": "c"
    }
  ],
  "d": {}
}
`},
	})
}

// These depend on taste, so they stay the way they are.
func TestTaste(t *testing.T) {
	runLayouts(t, false, []layoutTest{
		{"arguments below each other", "c", `
int x = f(a,
          b,
          c
         );
`},
		{"macros", "c", `
#define A(x) \
    do { \
      x \
    } while (0)
#endif
int a;
`},
		{"operators in front", "c", `
if (a
    && b
    || c) {
    d();
}
`},
		{"GNU's brackets", "c", `
if (a)
  {
    b ();
  }
else
  {
    c ();
  }
`},
		{"namespaces that aren't further in", "c", `
namespace a {
int b;
extern "C" {
int c;
}
}
`},
		{"namespaces that are", "c", `
namespace a {
    int b;
}
`},
		{"classes", "c", `
class A : public B,
          public C {
public:
    A(int a,
      int b)
        : a_(a),
          b_(b) {
        c();
    }
    unsigned long
        d;
private slots:
    void e() {
        goto f;
    f:
        g();
    }
};
`},
		{"cases at the switch", "c", `
switch (a) {
case 1:
    b();
default:
    c();
}
`},
		{"cases further in", "c", `
switch (a) {
    case 1:
        b();
        // about 1
    // about 2
    case 2:
        c();
}
`},
		{"cases on one line", "c", `
switch (a) {
case 1: return 2;
}
`},
		{"cases of several values", "java", `
switch (a) {
    case A,
         B:
        c();
}
`},
		{"further in after a bracket", "java", `
class A {
  void f(
      int a,
      int b) {
    g(
        a,
        b);
  }
}
`},
		{"commas in front", "javascript", `
var a = 1
  , b = 2
var c = [ 1
        , 2
        ]
`},
		{"choices below each other", "javascript", `
const a =
  b ? 1
  : c ? 2
  : 3
return b ? 1 :
  2
`},
		{"JSX", "javascript", `
const a = (
  <A b={c}>
    <B
      d={() => {
        e()
      }}
    />
    {/* a */}
    // b
    some text;
    {f && (
      <C />
    )}
  </A>
)
return <A>
  text
</A>;
`},
		{"values below each other", "css", `
a {
  src: url(a),
       url(b);
}
`},
	})
}
