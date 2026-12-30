/* Read struct tags once, when the package initializes. Keep field order for
   output and separate exact and folded indexes for decoding. */
static void json_fields(Parser *p) {
  /* At equal depth a tagged field wins. Tied candidates disappear. */
  emit(
      p,
      "const $jsonRecords:any={};"
      "function $jsonTag(s:string):string{let i=0;while(i<s.length){"
      "while(i<s.length&&s[i]===' ')i++;const start=i;"
      "while(i<s.length&&s[i]!==':'&&s.charCodeAt(i)>32&&s[i]!=='\"')i++;"
      "if(i===start||i+1>=s.length||s[i]!==':'||s[i+1]!=='\"')break;"
      "const key=s.slice(start,i);const quote=++i;i++;"
      "while(i<s.length&&s[i]!=='\"'){if(s[i]==='\\\\')i++;i++;}"
      "if(i>=s.length)break;i++;if(key==='json'){const r=$json.read(s.slice(quote,i));"
      "return r.ok?r.value:'';}}return '';}"
      "function $jsonShape(list:any[]):any{const all:any[]=[];const best:any={};"
      "for(let i=0;i<list.length;i++){const d=list[i];const tag=$jsonTag(d[1]);"
      "if(tag==='-')continue;const opts=tag.split(',');const name=opts[0]||d[0];"
      "const key='$go_'+d[0];if(d[2]&&!opts[0]){const "
      "nested=$jsonRecords['@'+d[2]].all;"
      "for(let j=0;j<nested.length;j++){const f=nested[j];"
      "all.push({...f,path:[key].concat(f.path)});}continue;}"
      "if(d[0][0]<'A'||d[0][0]>'Z')continue;"
      "all.push({name:name,key:key,path:[],tagged:!!opts[0],dynamic:d[3],"
      "omit:opts.indexOf('omitempty',1)>=0,quoted:d[4]&&opts.indexOf('string',1)>=0});}"
      "for(let i=0;i<all.length;i++){const f=all[i];const k='@'+f.name;"
      "const rank=f.path.length*2+(f.tagged?0:1);const prev=best[k];"
      "if(!prev||rank<prev.rank)best[k]={rank:rank,field:f};"
      "else if(rank===prev.rank)prev.field=null;}"
      "const order:any[]=[];const exact:any={};const folded:any={};"
      "for(let i=0;i<all.length;i++){const f=all[i];const k='@'+f.name;"
      "if(best[k].field!==f)continue;f.plain=$jsonQuote(f.name,false)+':';f.escaped=$"
      "htmlJSON(f.plain);order.push(f);exact[k]=f;"
      "const lower=k.toLowerCase();if(!folded[lower])folded[lower]=f;}"
      "return {all:all,order:order,exact:exact,folded:folded};}");
  /* An embedded record must already have been declared in this frontend. */
  size_t count = 0;
  for (GoType *t = p->types; t; t = t->next) {
    if (t->record) {
      count++;
    }
  }
  GoType **types = source_alloc(p->src->arena, (count + 1) * sizeof *types);
  size_t i = count;
  for (GoType *t = p->types; t; t = t->next) {
    if (t->record) {
      types[--i] = t;
    }
  }
  for (i = 0; i < count; i++) {
    GoType *t = types[i];
    emit(p, format(p, "$jsonRecords['@%s']=$jsonShape([", t->name));
    for (GoField *f = t->fields; f; f = f->next) {
      emit(p, format(p, "['%s',%s,'%s',%s,%s],", f->name,
                     f->tag ? string_literal(p, f->tag) : "''",
                     f->embedded && f->embedded->record ? f->embedded->name : "",
                     same(f->kind, "any") ? "true" : "false",
                     word(f->code, "number string boolean") ? "true" : "false"));
    }
    emit(p, "]);\n");
  }
  emit(p, "function $jsonOwner(v:any,f:any):any{for(let "
          "i=0;i<f.path.length;i++)v=v[f.path[i]];return v;}"
          "function "
          "$jsonEncodeFields(v:any,shape:any,html:boolean,seen:any[],parts:any[]):void{"
          "for(let i=0;i<shape.order.length;i++){const f=shape.order[i];const "
          "item=$jsonOwner(v,f)[f.key];"
          "if(f.omit&&(item===null||item.nilFlag||(!f.dynamic&&(!item||item.length===0)"
          ")))continue;"
          "let "
          "text=$jsonText(item,html,seen);if(f.quoted&&text!=='null')text=$jsonQuote("
          "text,html);"
          "parts.push((html?f.escaped:f.plain)+text);}}"
          "function $jsonDecodeFields(v:any,target:any,shape:any,state:any):any{"
          "for(let i=0;i<v.pairs.length;i++){const name=v.pairs[i][0];const k='@'+name;"
          "const f=shape.exact[k]||shape.folded[k.toLowerCase()];"
          "if(!f){if(state.strict&&state.problem.nilFlag)state.problem=$error('json: "
          "unknown field '+$jsonQuote(name,false),[]);continue;}"
          "const owner=$jsonOwner(target,f);let raw=v.pairs[i][1];"
          "try{if(f.quoted&&raw!==null){if(typeof raw!=='string')throw 'expected "
          "quoted value';"
          "const parsed=$json.read(raw);if(!parsed.ok)throw 'invalid quoted "
          "value';raw=parsed.value;}"
          "owner[f.key]=$jsonAssign(raw,f.dynamic?null:owner[f.key],state);"
          "}catch(e){if(state.problem.nilFlag)state.problem=$error(String(e),[]);}}"
          "return target;}");
}
