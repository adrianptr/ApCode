package syntax

var cBlockComment = block{open: "/*", close: "*/", kind: Comment}

var golang = general("go", rules{
	lineComments: []string{"//"},
	blocks:       []block{cBlockComment, {open: "`", close: "`", kind: String}},
	quotes:       `"`,
	charQuote:    '\'',
	keywords: words(`break case chan const continue default defer else fallthrough for func go
		goto if import interface map package range return select struct switch type var
		any bool byte comparable complex64 complex128 error float32 float64 int int8 int16
		int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr true false iota nil`),
})

const cWords = `auto break case char const continue default do double else enum extern float
	for goto if inline int long register restrict return short signed sizeof static struct
	switch typedef union unsigned void volatile while bool true false NULL`

var c = general("c", rules{
	lineComments: []string{"//"},
	blocks:       []block{cBlockComment},
	quotes:       `"`,
	charQuote:    '\'',
	wordChars:    "#",
	keywords:     words(cWords + ` #include #define #if #ifdef #ifndef #else #elif #endif #pragma #undef`),
})

var cpp = general("c++", rules{
	lineComments: []string{"//"},
	blocks:       []block{cBlockComment},
	quotes:       `"`,
	charQuote:    '\'',
	wordChars:    "#",
	keywords: words(cWords + ` #include #define #if #ifdef #ifndef #else #elif #endif #pragma
		#undef alignas alignof catch class concept consteval constexpr constinit co_await
		co_return co_yield decltype delete explicit export friend mutable namespace new
		noexcept nullptr operator override final private protected public requires
		static_assert static_cast dynamic_cast reinterpret_cast const_cast template this
		throw try typeid typename using virtual`),
})

var rust = general("rust", rules{
	lineComments: []string{"//"},
	blocks:       []block{cBlockComment, {open: `"`, close: `"`, kind: String, escape: true}},
	charQuote:    '\'',
	keywords: words(`as async await break const continue crate dyn else enum extern false fn for
		if impl in let loop match mod move mut pub ref return self Self static struct super
		trait true type unsafe use where while bool char str i8 i16 i32 i64 i128 isize u8
		u16 u32 u64 u128 usize f32 f64 String Vec Option Result Some None Ok Err`),
})

const javascriptWords = `async await break case catch class const continue debugger default delete
	do else export extends false finally for from function if import in instanceof let new null
	of return static super switch this throw true try typeof undefined var void while with yield`

var javascript = general("javascript", rules{
	lineComments: []string{"//"},
	blocks:       []block{cBlockComment, {open: "`", close: "`", kind: String, escape: true}},
	quotes:       `"'`,
	wordChars:    "$",
	keywords:     words(javascriptWords),
})

var typescript = general("typescript", rules{
	lineComments: []string{"//"},
	blocks:       []block{cBlockComment, {open: "`", close: "`", kind: String, escape: true}},
	quotes:       `"'`,
	wordChars:    "$",
	keywords: words(javascriptWords + ` abstract any as asserts bigint boolean declare enum
		implements infer interface is keyof module namespace never number object private
		protected public readonly satisfies string symbol type unknown`),
})

var java = general("java", rules{
	lineComments: []string{"//"},
	blocks:       []block{cBlockComment, {open: `"""`, close: `"""`, kind: String, escape: true}},
	quotes:       `"`,
	charQuote:    '\'',
	keywords: words(`abstract assert boolean break byte case catch char class const continue
		default do double else enum extends final finally float for goto if implements
		import instanceof int interface long native new null package private protected
		public record return sealed short static strictfp super switch synchronized this
		throw throws transient try var void volatile while yield true false`),
})

var python = general("python", rules{
	lineComments: []string{"#"},
	blocks: []block{
		{open: `"""`, close: `"""`, kind: String, escape: true},
		{open: `'''`, close: `'''`, kind: String, escape: true},
	},
	quotes: `"'`,
	keywords: words(`False None True and as assert async await break case class continue def del
		elif else except finally for from global if import in is lambda match nonlocal not or
		pass raise return try while with yield self`),
})

var php = general("php", rules{
	lineComments: []string{"//", "#"},
	blocks:       []block{cBlockComment},
	quotes:       `"'`,
	wordChars:    "$",
	ignoreCase:   true,
	keywords: words(`abstract and array as break callable case catch class clone const continue
		declare default do echo else elseif empty enddeclare endfor endforeach endif
		endswitch endwhile enum extends final finally fn for foreach function global goto
		if implements include include_once instanceof insteadof interface isset list match
		namespace new or print private protected public readonly require require_once return
		static switch throw trait try unset use var while xor yield true false null`),
})

var shell = general("shell", rules{
	lineComments: []string{"#"},
	wordComments: true,
	blocks: []block{
		{open: `"`, close: `"`, kind: String, escape: true},
		{open: `'`, close: `'`, kind: String},
	},
	keywords: words(`if then elif else fi for while until do done case esac in function return
		break continue exit export local readonly declare unset shift source set trap eval
		exec test echo printf read cd`),
})

var sql = general("sql", rules{
	lineComments: []string{"--"},
	blocks:       []block{cBlockComment, {open: `'`, close: `'`, kind: String}},
	quotes:       "\"`",
	ignoreCase:   true,
	keywords: words(`add all alter and as asc begin between by cascade case check column commit
		constraint create cross database default delete desc distinct drop else end except
		exists foreign from full group having if in index inner insert intersect into is
		join key left like limit not null offset on or order outer primary references right
		rollback select set table then transaction trigger union unique update values view
		when where with bigint boolean char date decimal float int integer numeric real
		serial smallint text time timestamp uuid varchar true false`),
})

var css = general("css", rules{
	blocks:    []block{cBlockComment},
	quotes:    `"'`,
	wordChars: "-@!",
	keywords: words(`@charset @font-face @import @keyframes @media @supports !important align-content
		align-items animation background background-color border border-radius bottom
		box-shadow box-sizing color content cursor display flex flex-direction float font
		font-family font-size font-weight gap grid grid-template-columns height
		justify-content left line-height margin margin-bottom margin-left margin-right
		margin-top max-height max-width min-height min-width opacity outline overflow
		padding padding-bottom padding-left padding-right padding-top position right
		text-align text-decoration text-transform top transform transition visibility
		white-space width z-index`),
})

var scss = general("scss", rules{
	lineComments: []string{"//"},
	wordComments: true,
	blocks:       []block{cBlockComment},
	quotes:       `"'`,
	wordChars:    "-@!$",
	keywords: words(`@charset @font-face @import @keyframes @media @supports @use @forward
		@mixin @include @extend @function @return @if @else @each @for @while !important
		!default !global align-items background background-color border border-radius
		bottom box-shadow color content cursor display flex flex-direction font
		font-family font-size font-weight gap grid height justify-content left line-height
		margin max-height max-width min-height min-width opacity outline overflow padding
		position right text-align text-decoration top transform transition width z-index`),
})

var jsonLanguage = general("json", rules{
	// Comments are accepted, for the variants of JSON that have them.
	lineComments: []string{"//"},
	blocks:       []block{cBlockComment},
	quotes:       `"`,
	keywords:     words("true false null"),
})

var byExtension = map[string]*Language{
	".go": golang,
	".md": markdown, ".markdown": markdown,
	".json": jsonLanguage, ".jsonc": jsonLanguage,
	".yaml": yaml, ".yml": yaml,
	".sh": shell, ".bash": shell, ".zsh": shell,
	".html": html, ".htm": html, ".xml": html, ".svg": html, ".vue": html,
	".css":  css,
	".scss": scss,
	".js":   javascript, ".mjs": javascript, ".cjs": javascript, ".jsx": javascript,
	".ts": typescript, ".mts": typescript, ".cts": typescript, ".tsx": typescript,
	".c": c, ".h": c,
	".cc": cpp, ".cpp": cpp, ".cxx": cpp, ".hh": cpp, ".hpp": cpp, ".hxx": cpp,
	".rs":   rust,
	".py":   python,
	".php":  php,
	".java": java,
	".sql":  sql,
	".toml": toml,
	".diff": diff, ".patch": diff,
	".ini": ini, ".cfg": ini, ".conf": ini,
}

var byName = map[string]*Language{
	".bashrc": shell, ".zshrc": shell, ".profile": shell,
	".editorconfig": ini, ".gitconfig": ini,
}
