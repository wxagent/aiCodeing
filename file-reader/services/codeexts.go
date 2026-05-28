package services

// CodeExtToLang maps file extension → highlight.js language identifier.
// Used by handlers for code preview and by archive for clickable file detection.
var CodeExtToLang = map[string]string{
	// Web 前端
	".css": "css", ".js": "javascript", ".ts": "typescript",
	".jsx": "jsx", ".tsx": "tsx",
	".vue": "vue",
	".sass": "sass", ".scss": "scss",
	".less": "less", ".styl": "stylus",
	".mjs": "javascript", ".cjs": "javascript",
	".cts": "typescript", ".mts": "typescript",
	// 后端语言
	".go": "go", ".py": "python",
	".java": "java", ".rb": "ruby",
	".php": "php", ".rs": "rust",
	".swift": "swift", ".kt": "kotlin", ".kts": "kotlin",
	".scala": "scala", ".dart": "dart",
	".groovy": "groovy", ".gradle": "groovy",
	".pl": "perl", ".pm": "perl",
	".lua": "lua", ".r": "r",
	".coffee": "coffeescript",
	// C / C++ / C# 系列
	".c": "c", ".h": "c",
	".cpp": "cpp", ".cc": "cpp", ".cxx": "cpp",
	".hpp": "cpp", ".hxx": "cpp",
	".m": "objectivec", ".mm": "objectivec",
	".cs": "csharp",
	// Shell 脚本
	".sh": "bash", ".bash": "bash", ".zsh": "bash",
	".fish": "bash",
	".ps1": "powershell", ".psm1": "powershell", ".psd1": "powershell",
	".bat": "dos", ".cmd": "dos",
	// 函数式语言
	".clj": "clojure", ".cljs": "clojure", ".edn": "clojure",
	".erl": "erlang", ".hrl": "erlang",
	".ex": "elixir", ".exs": "elixir",
	".hs": "haskell", ".lhs": "haskell",
	".ml": "ocaml", ".mli": "ocaml",
	".fs": "fsharp", ".fsx": "fsharp",
	".elm": "elm", ".purs": "purescript",
	// 数据 / 配置
	".json": "json", ".xml": "xml",
	".yaml": "yaml", ".yml": "yaml",
	".sql": "sql",
	".toml": "ini", ".ini": "ini",
	".cfg": "ini", ".conf": "ini",
	// 模板
	".pug": "pug", ".jade": "pug",
	".slim": "slim", ".haml": "haml",
	".erb": "erb",
	// 其他语言
	".vim": "vim",
	".lisp": "lisp", ".cl": "lisp",
	".zig": "zig", ".nim": "nim",
	".racket": "racket", ".rkt": "racket",
	".sml": "sml",
	".asm": "asm6502", ".s": "asm6502",
	".wasm": "wasm", ".wat": "wasm",
	".prisma": "prisma",
	".graphql": "graphql", ".gql": "graphql",
	".sol": "sol",
	".proto": "protobuf",
	".tf": "hcl", ".hcl": "hcl",
	".cmake": "cmake", ".mk": "makefile",
	".patch": "diff", ".diff": "diff",
	".tex": "tex", ".latex": "tex",
}
