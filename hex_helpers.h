/* The shared byte codec owns digit conversion. Go returns the valid prefix
 * on a malformed input and distinguishes a bad final digit from odd length. */
static void hex_helpers(Parser *p) {
  emit(p,
       "const $hexLength=$error('encoding/hex: odd length hex string',[]);"
       "function $hexSlice(s:any):any{return "
       "s.nilFlag&&!s.data?$nil($array([],0,0,0)):s;}"
       "function $hexEncode(s:any):string{return "
       "$hex.zx_bytes_encode_hex($values($hexSlice(s)));}"
       "function $hexWrite(dst:any,bytes:any[]):number{"
       "for(let i=0;i<bytes.length;i++)$store(dst,i,bytes[i]);return bytes.length;}"
       "function $hexText(src:any):string{const chars:string[]=[];"
       "for(let i=0;i<src.length;i++)chars.push(String.fromCharCode($read(src,i)));"
       "return chars.join('');}"
       "function $hexInvalid(b:number):any{const "
       "code=$hex.zx_bytes_encode_hex([b]).toUpperCase();"
       "const show=(b>=32&&b<127)||(b>160&&b!==173);"
       "return $error('encoding/hex: invalid byte: U+00'+code+(show?\" "
       "'\"+String.fromCharCode(b)+\"'\":''),[]);}"
       "function $hexDecode(src:any):any{const text=typeof src==='string';"
       "const s=text?src:$hexText(src);const bytes=$hex.zx_bytes_decode_hex(s);"
       "if(bytes!==undefined)return [bytes,{nilFlag:true}];"
       "let i=0;while(i<s.length&&$hex.zx_bytes_is_hex(s[i],1))i++;"
       "const prefix=$hex.zx_bytes_decode_hex(s.slice(0,i-i%2));"
       "if(i===s.length)return [prefix,$hexLength];"
       /* Strings supply UTF-8 bytes. Byte slices already contain the offending byte. */
       "const b=text?$encode(s.slice(i,i+2))[0]:s.charCodeAt(i);"
       "return [prefix,$hexInvalid(b)];}");
}
