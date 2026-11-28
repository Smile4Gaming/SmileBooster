module gamebooster

go 1.24

require (
	github.com/akavel/rsrc v0.10.2
	github.com/jchv/go-webview2 v0.0.0-20260205000000-000000000000
	github.com/jchv/go-winloader v0.0.0-20250406163304-c1995be93bd1
	golang.org/x/sys v0.33.0
)

replace github.com/jchv/go-webview2 => ./third_party/go-webview2

replace github.com/jchv/go-winloader => ./third_party/go-winloader

replace golang.org/x/sys => ./third_party/sys

replace github.com/akavel/rsrc => ./third_party/rsrc
