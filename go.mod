module github.com/mayukh/native-next

go 1.27.4

require (
	github.com/evanw/esbuild v0.28.2
	github.com/microsoft/TypeScript/tsc v0.0.0-20261218193212-fa381208a351
)

require (
	github.com/joho/godotenv v1.5.1 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/klauspost/cpuid/v2 v2.2.10 // indirect
	github.com/tdewolff/parse/v2 v2.25.0 // indirect
	github.com/tidwall/jsonc v0.3.4 // indirect
	github.com/zeebo/xxh3 v1.1.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace (
	github.com/mayukh/native-next/modules/bundle => ./modules/bundle
	github.com/mayukh/native-next/modules/construct => ./modules/construct
	github.com/mayukh/native-next/modules/transform => ./modules/transform
	github.com/mayukh/native-next/modules/understand => ./modules/understand
	github.com/mayukh/native-next/pkg/adapter => ./pkg/adapter
	github.com/microsoft/TypeScript/tsc => ./.tsgo
)
