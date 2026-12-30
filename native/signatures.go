package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"strings"
)

// syscall clients often define wrappers for many more system calls than a
// program uses. Type-check those wrappers against the installed Go signatures.
// Keep signature-only declarations out of item.files. Reaching an operation
// without a ZX implementation must fail at compile time.
func (p *program) syscallSignatures(item *pkg) ([]*ast.File, error) {
	// These records and interfaces have no platform implementation of their
	// own. Use the declarations from the same toolchain as their callers.
	records := map[string]bool{
		"Utsname": true, "IfInfomsg": true, "RtAttr": true, "NetlinkRouteAttr": true,
		"Credential": true, "SysProcIDMap": true, "ProcAttr": true, "SysProcAttr": true,
		"Cmsghdr": true, "SocketControlMessage": true, "Ucred": true,
		"Timeval": true, "Rusage": true, "WaitStatus": true,
		"Rlimit": true, "Conn": true, "RawConn": true, "Iovec": true, "Msghdr": true, "Dirent": true,
	}
	for _, suffix := range []string{"", "Inet4", "Inet6", "Unix", "Netlink", "Linklayer"} {
		records["Sockaddr"+suffix] = true
		records["RawSockaddr"+suffix] = true
	}
	records["RawSockaddrAny"], records["_Socklen"] = true, true
	known := maps.Clone(records)
	for _, file := range item.files {
		for _, d := range file.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					known[d.Name.Name] = true
				}
			case *ast.GenDecl:
				if d.Tok == token.TYPE {
					for _, spec := range d.Specs {
						known[spec.(*ast.TypeSpec).Name.Name] = true
					}
				}
			}
		}
	}
	files := append([]*ast.File(nil), item.files...)
	for _, name := range item.GoFiles {
		// listEnv selects portable Go algorithms. The C99 provider uses
		// Linux amd64 numbers for flags, errno and signals. Import their
		// names and text tables together from that ABI.
		if strings.HasPrefix(name, "zerrors_linux_") {
			name = "zerrors_linux_amd64.go"
		}
		file, err := parser.ParseFile(p.fset, filepath.Join(item.Dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		var declarations, implemented []ast.Decl
		for _, d := range file.Decls {
			if group, ok := d.(*ast.GenDecl); ok {
				if selectSyscallData(group, records) {
					declarations = append(declarations, group)
					if group.Tok == token.VAR {
						implemented = append(implemented, group)
					}
				}
				continue
			}
			fn, ok := d.(*ast.FuncDecl)
			if ok && fn.Body != nil && portableSyscall(fn) {
				declarations = append(declarations, fn)
				implemented = append(implemented, fn)
				continue
			}
			if !ok || fn.Recv != nil || !fn.Name.IsExported() || known[fn.Name.Name] || fn.Type.TypeParams != nil {
				continue
			}
			if !localTypes(fn.Type.Params, known) || !localTypes(fn.Type.Results, known) {
				continue
			}
			fn.Body = nil
			declarations = append(declarations, fn)
		}
		if len(declarations) != 0 {
			if len(implemented) > 0 {
				item.files = append(item.files, &ast.File{Name: file.Name, Decls: implemented})
			}
			file.Imports = syscallImports(file.Imports, declarations)
			if len(file.Imports) > 0 {
				group := &ast.GenDecl{Tok: token.IMPORT}
				for _, imp := range file.Imports {
					group.Specs = append(group.Specs, imp)
				}
				declarations = append([]ast.Decl{group}, declarations...)
			}
			file.Decls = declarations
			files = append(files, file)
		}
	}
	return files, nil
}

// Retain imports referenced by selected declarations, including aliases
// such as errorspkg. Other declarations use host-only packages.
func syscallImports(imports []*ast.ImportSpec, declarations []ast.Decl) []*ast.ImportSpec {
	if len(imports) == 0 {
		return nil
	}
	used := make(map[string]bool)
	for _, decl := range declarations {
		ast.Inspect(decl, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok {
					used[id.Name] = true
				}
			}
			return true
		})
	}
	var selected []*ast.ImportSpec
	for _, imp := range imports {
		local := filepath.Base(strings.Trim(imp.Path.Value, `"`))
		if imp.Name != nil {
			local = imp.Name.Name
		}
		if used[local] {
			selected = append(selected, imp)
		}
	}
	return selected
}

// Use the installed Go implementation for conversions and buffer codecs.
// Only the calls that consume the raw buffers belong in C.
func portableSyscall(fn *ast.FuncDecl) bool {
	if fn.Recv != nil {
		if fn.Name.Name == "sockaddr" || fn.Name.Name == "SetControllen" {
			return true
		}
		if typ, ok := fn.Recv.List[0].Type.(*ast.Ident); ok {
			switch typ.Name {
			case "Errno":
				return fn.Name.Name == "Error" || fn.Name.Name == "Is" || fn.Name.Name == "Timeout" || fn.Name.Name == "Temporary"
			case "Signal":
				return fn.Name.Name == "String" || fn.Name.Name == "Signal"
			}
		}
		ptr, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			return false
		}
		typ, ok := ptr.X.(*ast.Ident)
		if ok && (typ.Name == "Timespec" || typ.Name == "Timeval") {
			return fn.Name.Name == "Unix" || fn.Name.Name == "Nano"
		}
		return ok && typ.Name == "Cmsghdr" && (fn.Name.Name == "SetLen" || fn.Name.Name == "data")
	}
	switch fn.Name.Name {
	case "Access", "Chmod", "Creat", "Mkdir", "Link", "Symlink", "Readlink", "Rename",
		"StringBytePtr", "StringByteSlice", "BytePtrFromString", "ByteSliceFromString", "StringSlicePtr", "SlicePtrFromStrings",
		"TimespecToNsec", "TimevalToNsec", "NsecToTimespec", "NsecToTimeval", "setTimespec", "setTimeval",
		"ParseDirent", "readInt", "readIntLE", "readIntBE", "direntIno", "direntNamlen", "direntReclen", "ReadDirent",
		"CmsgLen", "CmsgSpace", "cmsgAlignOf", "ParseSocketControlMessage", "socketControlMessageHeaderAndData",
		"UnixRights", "ParseUnixRights", "UnixCredentials", "ParseUnixCredentials",
		"Sendmsg", "SendmsgN", "sendmsgN", "Recvmsg", "recvmsgRaw",
		"recvfromInet4", "recvfromInet6", "recvmsgInet4", "recvmsgInet6",
		"sendtoInet4", "sendtoInet6", "sendmsgNInet4", "sendmsgNInet6",
		"Bind", "Connect", "Recvfrom", "Sendto", "Getpeername", "Getsockname", "Accept", "Accept4", "anyToSockaddr":
		return true
	}
	return false
}

// Select only independent declarations. In particular, removing another
// constant from a group must never change the value of an iota expression.
func selectSyscallData(group *ast.GenDecl, records map[string]bool) bool {
	var specs []ast.Spec
	for _, spec := range group.Specs {
		switch x := spec.(type) {
		case *ast.TypeSpec:
			if records[x.Name.Name] {
				specs = append(specs, x)
			}
		case *ast.ValueSpec:
			if group.Tok == token.VAR && len(x.Names) == 1 && (x.Names[0].Name == "errors" || x.Names[0].Name == "signals") {
				specs = append(specs, x)
				continue
			}
			if group.Tok != token.CONST || len(x.Names) != 1 || len(x.Values) != 1 || x.Type != nil {
				continue
			}
			if call, ok := x.Values[0].(*ast.CallExpr); ok && len(call.Args) == 1 {
				typ, named := call.Fun.(*ast.Ident)
				_, literal := call.Args[0].(*ast.BasicLit)
				if named && literal && (typ.Name == "Errno" || typ.Name == "Signal") {
					specs = append(specs, x)
				}
				continue
			}
			if _, literal := x.Values[0].(*ast.BasicLit); !literal {
				continue
			}
			name := x.Names[0].Name
			if name == "SOMAXCONN" || strings.HasPrefix(name, "SizeofSockaddr") ||
				name == "sizeofPtr" || name == "SizeofCmsghdr" || name == "SizeofUcred" {
				specs = append(specs, x)
				continue
			}
			prefix, _, ok := strings.Cut(x.Names[0].Name, "_")
			if !ok {
				continue
			}
			switch prefix {
			case "O", "S", "SYS", "MSG", "SCM", "AF", "DT", "IPPROTO", "IPV6", "IP", "TCP", "IFF", "IFLA":
				specs = append(specs, x)
			}
		}
	}
	group.Specs = specs
	return len(specs) != 0
}

// Only use types already defined in the overlay or the Go universe. Importing
// the host runtime's internal packages would give these types new identities.
func localTypes(fields *ast.FieldList, known map[string]bool) bool {
	if fields == nil {
		return true
	}
	for _, field := range fields.List {
		valid := true
		ast.Inspect(field.Type, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				valid = false
			case *ast.Ident:
				_, builtin := types.Universe.Lookup(x.Name).(*types.TypeName)
				valid = valid && (known[x.Name] || builtin)
			}
			return valid
		})
		if !valid {
			return false
		}
	}
	return true
}
