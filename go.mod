module github.com/empijei/web-proxy

go 1.27.5

ignore (
	./e2e/node_modules
	./ui/web-client/node_modules
)

require (
	github.com/elazarl/goproxy v1.8.2
	github.com/empijei/chans v0.0.0-20260309041521-2bfe9e405d56
	github.com/empijei/srpc v0.1.0
	github.com/empijei/tst v0.1.1
	github.com/google/go-cmp v0.7.0
	github.com/magefile/mage v1.17.2
	modernc.org/sqlite v1.64.0
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/net v0.43.0 // indirect
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/text v0.28.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

tool github.com/magefile/mage
