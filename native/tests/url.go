package main

import (
	"fmt"
	"net/url"
)

func main() {
	const input = "https://[::1]:8443/a%2Fb/c?q=one+two&q=3#x%2Fy"
	u, err := url.Parse(input)
	if err != nil {
		panic(err)
	}
	fmt.Println(u.String(), u.Scheme, u.IsAbs(), u.Hostname(), u.Port(), u.RequestURI(), u.EscapedPath(), u.EscapedFragment())
	ref, e := u.Parse("../d?flag#hi")
	rel, parseErr := url.Parse("../d?flag#hi")
	fmt.Println(e == nil, parseErr == nil, ref.String(), u.ResolveReference(rel).String(), u.JoinPath("..", "e f").String())
	fmt.Println(url.JoinPath(input, ".", "next/"))
	fmt.Println(url.ParseRequestURI("/a%2Fb?x=1"))
	copyURL := u.Clone()
	user := url.User("one:two")
	fmt.Println(user.Username(), user.String())
	fmt.Println(user.Password())
	copyURL.User = url.UserPassword("a+b", "")
	fmt.Println(copyURL.User.Password())
	fmt.Println(copyURL.Redacted(), copyURL.String(), u.String())
	bytes, e := copyURL.MarshalBinary()
	data, ae := copyURL.AppendBinary([]byte("+"))
	var decoded url.URL
	fmt.Println(e == nil, ae == nil, string(data), decoded.UnmarshalBinary(bytes) == nil, decoded.String())
	values := u.Query()
	clone := values.Clone()
	clone.Add("q", "new value")
	clone.Set("a", "+/?!")
	clone.Del("missing")
	fmt.Println(values.Encode(), clone.Get("q"), clone.Has("a"), clone.Encode())
	clone.Del("q")
	fmt.Println(clone.Has("q"), clone.Encode())
	partial, qe := url.ParseQuery("a=1&bad=%xx&b=2")
	fmt.Println(partial.Encode(), qe != nil)
	for _, s := range []string{"a+b c/日本", "%3F%2F+", "%zz"} {
		fmt.Println(url.QueryEscape(s), url.PathEscape(s))
		fmt.Println(url.PathUnescape(s))
		fmt.Println(url.QueryUnescape(s))
	}
	_, bad := url.Parse("https://[broken")
	failure := bad.(*url.Error)
	fmt.Println(failure.Error(), failure.Unwrap() == failure.Err, failure.Timeout(), failure.Temporary())
	fmt.Println(url.EscapeError("%zz").Error(), url.InvalidHostError(" ").Error())
}
