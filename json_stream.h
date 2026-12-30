static void json_stream_helpers(Parser *p) {
  /* The shared JSON reader validates each value. Retain the spelling of a
     number through interface assignment and marshal it without quoting. */
  emit(p, "function $jsonNumberValid(s:string):boolean{"
          "const result=$json.read(s);"
          "return result.ok&&typeof result.value==='number'&&s.trim()===s;}"
          "function $jsonNumber(s:string):any{return "
          "{$kind:'json.Number',$go_String:()=>s,");
  if ((p->libraries & FLOAT_TEXT) == FLOAT_TEXT) {
    emit(p, "$go_Int64:()=>$integer(s,10,64,true,'ParseInt'),"
            "$go_Float64:()=>$parseFloat(s,64,'ParseFloat')");
  }
  emit(p,
       "};}"
       "const $jsonDelimiters:any={};"
       "function "
       "$jsonDelim(b:number):any{if(!$jsonDelimiters[b])$jsonDelimiters[b]={$kind:'"
       "json.Delim',$go_String:()=>String.fromCodePoint(b)};return $jsonDelimiters[b];}"
       "function $jsonNumberTarget(dst:any):boolean{return "
       "dst!==null&&!dst.dynamic&&dst.get&&dst.get().$kind==='json.Number';}"
       "function $jsonRead(text:string,raw:boolean):any{return "
       "raw?$json.read(text,{onObject:$jsonPairs,onNumber:$jsonNumber}):$json.read("
       "text,{onObject:$jsonPairs});}");
  /* Keep a byte cursor, since Go counts UTF-8 bytes even when the runtime
     represents a decoded string with a different number of code units. */
  emit(p, "function $jsonDecoder(reader:any):any{"
          "const chunk=$array([],512,null,0);let pos=0;let end=0;let base=0;"
          "let error:any=$none();let terminal:any=$none();let numbers=false;let "
          "strict=false;"
          "const peek=():number=>{while(pos===end){"
          "if(!terminal.nilFlag){if($ended(terminal))return -1;throw terminal;}"
          "const r=reader.$go_Read(chunk);base+=pos;pos=0;end=r[0];terminal=r[1];}"
          "return chunk.data[pos];};"
          "const skip=():number=>{let "
          "b=peek();while(b===32||b===9||b===10||b===13){pos++;b=peek();}return b;};"
          "const invalid=()=>{throw $error('invalid JSON token',[]);};"
          "const truncated=()=>{throw $error('unexpected EOF',[]);};");
  /* Frame a single value without consuming the following token. Numbers
     need lookahead. A completed string or container does not need a read. */
  emit(p, "const value=(raw:boolean):any=>{const data:any[]=[];"
          "const take=():number=>{const "
          "b=peek();if(b<0)truncated();pos++;data.push(b);return b;};"
          "const first=peek();"
          "if(first===34||first===91||first===123){let depth=0;let quoted=false;"
          "do{const b=take();if(quoted){if(b===92)take();else if(b===34)quoted=false;}"
          "else if(b===34)quoted=true;else if(b===91||b===123)depth++;else "
          "if(b===93||b===125)depth--;"
          "}while(quoted||depth>0);}"
          "else if(first===110||first===116||first===102){const "
          "word=first===110?'null':first===116?'true':'false';"
          "for(let j=0;j<word.length;j++){if(take()!==word.charCodeAt(j))invalid();}}"
          "else{const digit=():boolean=>{const c=peek();return c>=48&&c<=57;};"
          "const "
          "digits=()=>{if(peek()<0)truncated();if(!digit())invalid();while(digit())"
          "take();};"
          "if(first===45)take();if(peek()===48)take();else digits();"
          "if(peek()===46){take();digits();}"
          "if(peek()===69||peek()===101){take();if(peek()===43||peek()===45)take();"
          "digits();}}"
          "const text=$string($array(data,null,null,0));"
          "const result=$jsonRead(text,raw);"
          "if(!result.ok)throw $error(result.code,[]);return result.value;};");
  /* Stack entries are the open delimiter, whether a comma is due, and
     whether an object key was just read. Decode and Token share this state. */
  emit(p, "const stack:any[]=[];"
          "const next=(token:boolean,dst:any):any=>{"
          "if(!error.nilFlag)return [$none(),error];"
          "try{let b=skip();const parent=stack.length?stack[stack.length-1]:null;"
          "if(b<0){if(parent!==null&&!token)truncated();return [$none(),$eof()];}"
          "let key=false;"
          "if(parent!==null){"
          "if(b===parent.close&&!parent.colon){if(!token)invalid();stack.pop();pos++;"
          "return [$jsonDelim(b),$none()];}"
          "if(parent.colon||parent.comma){if(b!==(parent.colon?58:44))invalid();pos++;"
          "b=skip();if(b<0)truncated();}"
          "key=parent.close===125&&!parent.colon;if(key&&(!token||b!==34))invalid();}"
          "if(b===93||b===125)invalid();"
          "const opening=token&&(b===91||b===123);"
          "let item:any=null;"
          "if(opening){pos++;stack.push({close:b+2,comma:false,colon:false});item=$"
          "jsonDelim(b);}"
          "else item=value(numbers||$jsonNumberTarget(dst));"
          "if(parent!==null){parent.colon=key;parent.comma=!key;}"
          "if(token)return [item===null?$none():item,$none()];"
          "return [$none(),$jsonSet(dst,item,strict)];"
          "}catch(e){error=e;return [$none(),error];}};"
          "return "
          "{$go_DisallowUnknownFields:()=>{strict=true;},$go_UseNumber:()=>{numbers="
          "true;},$go_InputOffset:()=>base+pos,"
          "$go_Buffered:()=>$reader($part(chunk,pos,end,null)),"
          "$go_More:()=>{if(!error.nilFlag)return false;try{const b=skip();return "
          "b>=0&&b!==93&&b!==125;}catch(e){error=e;return false;}},"
          "$go_Token:()=>next(true,null),$go_Decode:(dst:any)=>next(false,dst)[1]};}");
}
