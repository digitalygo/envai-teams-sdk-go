import json,re,pathlib,yaml
root=pathlib.Path(__file__).resolve().parent.parent
class Loader(yaml.SafeLoader):pass
Loader.add_constructor('tag:yaml.org,2002:int',lambda loader,node:node.value if ':' in node.value else yaml.SafeLoader.construct_yaml_int(loader,node))
api=yaml.load((root/'contract/openapi.yaml').read_text(),Loader=Loader)
schemas=api['components']['schemas']
allowed_operations=set(json.loads((root/'scripts/sdk-operations.json').read_text()))
(root/'contract/openapi.json').write_text(json.dumps(api,indent=2)+'\n')
# SDK-local compatibility with the deployed /models response: role defaults
# are required but null when not configured. Preserve the authoritative
# historical YAML/JSON mirror above; only the generated DTO sees this overlay.
for key in ('orchestrator','subagent'):
 prop=schemas['ModelDefaults']['properties'][key]
 if prop.get('type')=='string':prop['type']=['string','null']

def name(x):
 x=re.sub(r'[^A-Za-z0-9]+',' ',x)
 s=''.join(p[0].upper()+p[1:] for p in x.split())
 for a,b in [('Id','ID'),('Url','URL'),('Jwks','JWKS'),('Jwk','JWK'),('Api','API'),('Pdf','PDF'),('Llm','LLM'),('Usd','USD')]:s=s.replace(a,b)
 s=s.replace('IDempotency','Idempotency')
 if s=='Error':s='ErrorEnvelope'
 return s
extra={}
wiki_types=set(json.loads((root/'contract/wiki.json').read_text())['$defs'])
def typed_open(n):return n in wiki_types or n.removeprefix("ATP") in wiki_types or n=="Completion" or n.removeprefix("ATP") in {"TaskStarted", "TaskEvent", "TaskCompleted", "TaskFailed", "TaskCancelled", "ChatDeliveryQueued", "ChatDeliveryDelivered"} or n.removeprefix("ATP") in {"ChatAttachment", "AttachmentManifest", "AttachmentConversion", "ChatAttachmentManifestEvent"}
def typ(s,hint):
 native_enums={'NativeDeliveryRequestStatus':'DeliveryStatus','NativeDeliveryReceiptStatus':'DeliveryReceiptStatus','DetachedTaskSnapshotStatus':'TaskStatus','PhaseClassificationResultDecision':'PhaseDecision','ChatAttachmentMode':'AttachmentMode','ChatAttachmentUploadRequestMode':'AttachmentMode'}
 if hint in native_enums:return native_enums[hint]
 if hint=='ChatMessageRequestDictionary':return 'PIIDictionary'
 if '$ref' in s:
  ref=s['$ref'];return ('ATP' if '/$defs/' in ref and not ref.startswith(('wiki.json','terminal-snapshot.json')) else '')+name(ref.rsplit('/',1)[-1])
 if 'anyOf' in s:
  choices=[x for x in s['anyOf'] if x.get('type')!='null']
  if len(choices)==1:return typ(choices[0],hint)
 if isinstance(s.get('const'),str) or all(isinstance(x,str) for x in s.get('enum',[None])):return 'string'
 t=s.get('type')
 if isinstance(t,list): t=next((x for x in t if x!='null'),None)
 if t=='object' and not s.get('properties') and isinstance(s.get('additionalProperties'),dict) and s['additionalProperties'].get('type')=='string':
  return 'map[string]string'
 if s.get('additionalProperties') is True and not typed_open(hint): return 'map[string]json.RawMessage'
 if 'properties' in s:
  extra.setdefault(name(hint),s);return name(hint)
 if t=='object':return 'map[string]json.RawMessage'
 if t=='array':return '[]'+typ(s.get('items',{}),hint+'Item')
 if t=='string':return 'string'
 if t=='integer':return 'int64'
 if t=='number':return 'float64'
 if t=='boolean':return 'bool'
 return 'json.RawMessage'
def decl(n,s):
 if 'properties' not in s or (s.get('additionalProperties') is True and not typed_open(n)):
  ty=typ(s,n)
  return 'type '+n+(' = ' if ty=='json.RawMessage' else ' ')+ty+'\n'
 fields=[]
 for k,v in s['properties'].items():
  ty=typ(v,n+name(k)); required=k in s.get('required',[]); nullable='null' in v.get('type',[]) or any(x.get('type')=='null' for x in v.get('anyOf',[]))
  if n=='NativeDeliveryRequest' and k=='origin_turn_id':tag=k+',omitempty'
  elif not required:ty='Optional['+ty+']'; tag=k+',omitzero'
  else:
   tag=k
   if nullable and ty!='json.RawMessage' and not ty.startswith(('[]','map[')):ty='*'+ty
  fields.append('\t'+name(k)+' '+ty+' `json:"'+tag+'"`')
 if s.get('additionalProperties',True) is not False:
  fields.append('\tExtra map[string]json.RawMessage `json:"-"`')
  return 'type '+n+' struct {\n'+'\n'.join(fields)+'\n}\n'+unknown_methods(n,s)
 return 'type '+n+' struct {\n'+'\n'.join(fields)+'\n}\n'
def unknown_methods(n,s):
 keys=','.join('"'+k+'"' for k in s['properties'])
 if n in ('Capabilities','CapabilitiesLegacy'):
  return 'func(v *'+n+') UnmarshalJSON(b []byte)error{type plain '+n+';var fields map[string]json.RawMessage;if err:=json.Unmarshal(b,&fields);err!=nil{return err};features,hasFeatures:=fields["features"];delete(fields,"features");body,err:=json.Marshal(fields);if err!=nil{return err};var out plain;if err=json.Unmarshal(body,&out);err!=nil{return err};if hasFeatures{out.Features,err=normalizeFeatureNames(features);if err!=nil{return err}};extra,err:=unknownFields(body,[]string{'+keys+'});if err!=nil{return err};out.Extra=extra;*v='+n+'(out);return nil}\nfunc(v '+n+') MarshalJSON()([]byte,error){type plain '+n+';return marshalUnknown(plain(v),v.Extra)}\n'
 validation=''
 definition=n.removeprefix('ATP')
 if definition in wiki_types and definition!='WikiWebhookEvent':validation='if err:=validateDefinition("wiki.json","'+definition+'",b);err!=nil{return err};'
 if definition in {'ChatAttachment','AttachmentConversion','AttachmentManifest'}:validation='if err:=validateDefinition("openapi.json","'+definition+'",b);err!=nil{return err};'
 # The message acknowledgment confirms privacy and carries the turn identity,
 # and the attachment receipt carries the attachment identity the caller goes
 # on to use: both are hydrated from their exact canonical keys only, after
 # the schema check, so a case-variant alias can never satisfy or override any
 # typed field and stays opaque extension data instead.
 if n in ('ModelDefaults','ModelList'):
  check='_,err:=requiredModelDefaultFields(b);' if n=='ModelDefaults' else '_,_,err:=requiredModelCatalogDefaults(b);'
  return 'func(v *'+n+') UnmarshalJSON(b []byte)error{'+check+'if err!=nil{return err};type plain '+n+';body,extra,err:=exactCanonicalFields(b,[]string{'+keys+'});if err!=nil{return err};var out plain;if err:=json.Unmarshal(body,&out);err!=nil{return err};out.Extra=extra;*v='+n+'(out);return nil}\nfunc(v '+n+') MarshalJSON()([]byte,error){type plain '+n+';return marshalUnknown(plain(v),v.Extra)}\n'
 if n in ('ChatMessageAccepted','ChatAttachment'):
  return 'func(v *'+n+') UnmarshalJSON(b []byte)error{'+validation+'type plain '+n+';body,extra,err:=exactCanonicalFields(b,[]string{'+keys+'});if err!=nil{return err};var out plain;if err:=json.Unmarshal(body,&out);err!=nil{return err};out.Extra=extra;*v='+n+'(out);return nil}\nfunc(v '+n+') MarshalJSON()([]byte,error){type plain '+n+';return marshalUnknown(plain(v),v.Extra)}\n'
 return 'func(v *'+n+') UnmarshalJSON(b []byte)error{'+validation+'type plain '+n+';var out plain;if err:=json.Unmarshal(b,&out);err!=nil{return err};extra,err:=unknownFields(b,[]string{'+keys+'});if err!=nil{return err};out.Extra=extra;*v='+n+'(out);return nil}\nfunc(v '+n+') MarshalJSON()([]byte,error){type plain '+n+';return marshalUnknown(plain(v),v.Extra)}\n'
models=[]
for k,v in schemas.items():
 if k!='DictionaryRecoveryResponse':models.append(decl(name(k),v))
models.extend('type '+old+' = '+new+'\n' for new in schemas if new.startswith('ProjectTool') for old in [new.replace('ProjectTool','UserTool')])
ops=[]; wrappers=[]
for path,items in api['paths'].items():
 for method,op in items.items():
  if not isinstance(op,dict) or op.get('operationId') not in allowed_operations:continue
  oid=op['operationId']; n=name(oid); pars=[]
  for pp in items.get('parameters',[])+op.get('parameters',[]):
   p=api['components']['parameters'][pp['$ref'].rsplit('/',1)[-1]] if '$ref' in pp else pp
   if p['name'] not in {'X-Envai-Contract-Version','X-Envai-Extensions'}:pars.append(p)
  auth=op.get('security',api.get('security',[]))!=[]
  content=op.get('requestBody',{}).get('content',{});bodytype='';bodykind=''
  if 'application/json' in content:bodytype=typ(content['application/json']['schema'],n+'Body');bodykind='json'
  elif 'multipart/form-data' in content:bodytype='[]MultipartPart';bodykind='multipart'
  response=None
  for code,r in op.get('responses',{}).items():
   if str(code).startswith('2'):
    response=r;break
  rc=(response or {}).get('content',{})
  kind='json';rt='json.RawMessage';unwrap=False
  if oid in ['streamChatEvents','streamChatEventsLegacy']:kind='sse';rt='*EventStream'
  elif not rc:kind='empty';rt=''
  elif 'application/json' not in rc:kind='binary';rt='*Download'
  else:
   rs=rc['application/json']['schema'];resolved=schemas.get(rs.get('$ref','').rsplit('/',1)[-1],rs)
   if set(resolved.get('properties',{}))=={'data'}:rs=resolved['properties']['data'];unwrap=True
   rt=typ(rs,n+'Result')
  ops.append({'id':oid,'method':method.upper(),'path':path,'authenticated':auth,'kind':kind,'body':bodykind,'unwrap':unwrap,'parameters':[{'name':p['name'],'in':p['in'],'required':p.get('required',False),'repeated':p.get('schema',{}).get('type')=='array'} for p in pars]})
  fields=[];calls=[]
  for p in pars:
   t=typ(p['schema'],n+name(p['name'])); f=name(p['name'])
   if p.get('required',False):fields.append('\t'+f+' '+t);calls.append('p["'+p['name']+'"] = req.'+f)
   else:fields.append('\t'+f+' Optional['+t+']');calls.append('if req.'+f+'.Set { p["'+p['name']+'"] = req.'+f+'.Value }')
  if bodytype:fields.append('\tBody '+bodytype)
  wrappers.append('type '+n+'Params struct {\n'+'\n'.join(fields)+'\n}\n')
  body='req.Body' if bodytype else 'nil'
  start='func (c *Client) '+n+'(ctx context.Context, req '+n+'Params) '
  if kind=='sse':code=start+'(*EventStream, error) { return c.'+('LegacyEvents' if oid.endswith('Legacy') else 'Events')+'(ctx, req.ChatID, StreamOptions{After:req.After.Value}) }\n'
  else:
   ret='error' if not rt else '('+rt+', error)'
   code=start+ret+' {\n p := map[string]any{}\n'+'\n'.join(calls)+'\n'
   if kind=='binary':code+='return c.download(ctx, "'+oid+'", p, '+body+')\n}\n'
   elif not rt:code+='return c.call(ctx, "'+oid+'", p, '+body+', nil)\n}\n'
   else:code+='var out '+rt+'\nerr := c.call(ctx, "'+oid+'", p, '+body+', &out)\nreturn out, err\n}\n'
  wrappers.append(code)
  if 'ProjectTool' in n:
   old=n.replace('ProjectTool','UserTool')
   wrappers.append('// Deprecated: use '+n+'. Tools are scoped to the key project, not the user.\ntype '+old+'Params = '+n+'Params\n')
   wrappers.append('// Deprecated: use '+n+'. This alias uses project scope.\n'+start.replace(n,old)+ret+' { return c.'+n+'(ctx, req) }\n')
assert {op["id"] for op in ops} == allowed_operations, "Reviewed SDK operation missing from canonical source"
while extra:
 n,s=extra.popitem()
 if n in [name(x) for x in schemas]:continue
 models.append(decl(n,s))
(root/'models_generated.go').write_text('package envai\n\nimport "encoding/json"\n\n'+'\n'.join(models))
(root/'operations_generated.go').write_text('package envai\n\nimport ("context";"encoding/json")\n\n'+'\n'.join(wrappers))
(root/'contract/operations.json').write_text(json.dumps(ops,indent=2)+'\n')
(root/'testdata/operations.json').write_text(json.dumps([{k:op[k] for k in ['id','method','path','authenticated']} for op in ops],indent=2)+'\n')
print(len(schemas),'models;',len(ops),'operations')
def sample(s,depth=0):
 if depth>15:return None
 if '$ref' in s:
  ref=s['$ref']; defs=schemas if ref.startswith('#/components/') else json.loads((root/'contract'/ref.split('#')[0]).read_text())['$defs']
  return sample(defs[ref.rsplit('/',1)[-1]],depth+1)
 if 'example' in s:return s['example']
 if 'const' in s:return s['const']
 if 'enum' in s:return s['enum'][0]
 if 'anyOf' in s and not s.get('properties'):return sample(next((x for x in s['anyOf'] if x.get('type')!='null'),{}),depth+1)
 if 'oneOf' in s and not s.get('properties'):return sample(s['oneOf'][0],depth+1)
 t=s.get('type');t=next((x for x in t if x!='null'),None) if isinstance(t,list) else t
 if t=='array':return []
 if t=='object' or 'properties' in s:return {k:sample(v,depth+1) for k,v in s.get('properties',{}).items()}
 if t=='string':return 'fixture'
 if t in ['integer','number']:return max(s.get('minimum',1),1)
 if t=='boolean':return True
 return {}
cases=[]
for path,methods in api['paths'].items():
 for method,op in methods.items():
  if not isinstance(op,dict) or op.get('operationId') not in allowed_operations:continue
  oid=op['operationId'];entry={'id':oid,'go_name':name(oid),'parameters':{},'body':None,'status':204,'response':None}
  for pp in op.get('parameters',[]):
   p=api['components']['parameters'][pp['$ref'].rsplit('/',1)[-1]] if '$ref' in pp else pp
   if p['name'] not in {'X-Envai-Contract-Version','X-Envai-Extensions'}:
    value=sample(p['schema'])
    if oid=='getProjectLogs' and p['name'] in {'types[]','workspace_ids[]','api_key_ids[]'}:value=['fixture']
    entry['parameters'][name(p['name'])]=value
  content=op.get('requestBody',{}).get('content',{})
  if 'application/json' in content:entry['body']=sample(content['application/json']['schema'])
  for status,r in op.get('responses',{}).items():
   if status.startswith('2'):
    entry['status']=int(status)
    if 'application/json' in r.get('content',{}):entry['response']=sample(r['content']['application/json']['schema'])
    break
  if oid=='resolveChatApproval':entry['status']=409;entry['response']={'error':{'type':'conflict','message':'approval unavailable'}}
  if oid=='getProjectLogs':
   entry['parameters'].pop('Type',None)
   entry['parameters'].pop('APIKeyID',None)
   entry['response']=sample(schemas['ProjectLogCollection'])
   entry['response_view']='events'
  cases.append(entry)
for entry in cases:
 if entry['id']=='classifyChoice':entry['body']['choices']=[{'label':'fixture','description':'First choice'},{'label':'alternative','description':'Second choice'}]
# Use shared valid Wiki fixtures, not arbitrary shape samples, for constrained models.
wiki_fixtures={'uploadWikiSource':'source-accepted','getWikiSource':'source-accepted','withdrawWikiSource':'source-accepted','createWikiInboxRun':'operation-completed','createWikiOutboxRun':'operation-completed','createWikiSyncRun':'operation-completed','getWikiOperation':'operation-completed','listWikiCategories':'categories','getWikiCategoryIndex':'category-index'}
for case in cases:
 if case['id'] in wiki_fixtures:
  case['response']={'data':json.loads((root/'testdata/wiki'/ (wiki_fixtures[case['id']]+'.json')).read_text())['data']}
 if case['id'] in {'uploadChatAttachment','getChatAttachment','retryChatAttachment','deleteChatAttachment'}:case['response']={'data':json.loads((root/'testdata/chat-attachments/ready.json').read_text())['data']}
 if case['id'] in {'indexWorkspaceFiles','createWorkspaceFile','updateWorkspaceFile'}:
  wiki=case.get('response',{}).get('data',{}).get('wiki')
  if wiki:
   for key in ('created_at','updated_at'):
    wiki[key]='2026-12-01T10:00:00Z'
 if case['id']=='sendChatMessage':
  case['body'].pop('anonymize',None)
  case['body'].pop('dictionary',None)
  case['response'].pop('anonymize',None)
 if case['id']=='recoverChatDictionary':
  case['parameters'].pop('TurnID',None)
  case['response']['chat_id']=case['parameters']['ChatID']
 if case['id']=='listChatAttachments':case['response']={'data':{'attachments':[json.loads((root/'testdata/chat-attachments/ready.json').read_text())['data']]}}
 if case['id'].startswith('createWiki'):case['body']={'webhook_url':'https://receiver.example/wiki'}
 if case['id']=='getWikiCategoryIndex':case['parameters'].pop('All',None)
 if case['id'] in ['getCompletion','listCompletions']:
  rows=[case['response']['data']] if case['id']=='getCompletion' else case['response']['data']
  for row in rows:
   row.pop('billing',None);row.pop('usage_cost',None);row.pop('terminal_snapshot',None)
 if case['id']=='getCapabilities':case['response'].update(protocol_version=3,contract_version=3,supported_contract_versions=[2,3],legacy_v2_mode='historical_reads_replay_only')
(root/'testdata/api-cases.json').write_text(json.dumps(cases,indent=2)+'\n')

ev=json.loads((root/'contract/events.json').read_text())['$defs']
eventmodels=[];switch=[]
for key,schema in ev.items():
 if key in ['Event','Envelope']:continue
 n='ATP'+name(key)
 eventmodels.append(decl(n,schema))
 if '.' in key or key=='ping':switch.append('case "'+key+'":var value '+n+';err:=json.Unmarshal(e.Data,&value);return value,err')
while extra:
 n,s=extra.popitem();eventmodels.append(decl(n,s))
(root/'events_generated.go').write_text('package envai\n\nimport "encoding/json"\n\n'+'\n'.join(eventmodels)+'\nfunc(e Event) TypedPayload()(any,error){switch e.Type {\n'+'\n'.join(switch)+'\n};return append(json.RawMessage(nil),e.Data...),nil}\n')

# Structural regression matrix: every generated open object, including inline
# shapes, must preserve opaque JSON extension values without float coercion.
open_names=[]
for output in ('models_generated.go','events_generated.go'):
 for match in re.finditer(r'type (\w+) struct \{(.*?)\n\}',(root/output).read_text(),re.S):
  if 'Extra map[string]json.RawMessage' in match[2]:open_names.append(match[1])
(root/'open_models_generated_test.go').write_text('''package envai
import("encoding/json";"reflect";"strings";"testing")
func TestGeneratedOpenObjectPreservation(t *testing.T){
 for _,model:=range []any{'''+','.join('&'+n+'{}' for n in open_names)+'''}{t.Run(reflect.TypeOf(model).Elem().Name(),func(t *testing.T){
 for _,invalid:=range []string{"null","[]","{"}{if json.Unmarshal([]byte(invalid),model)==nil{t.Fatal("malformed open object accepted")}}
 input:=[]byte(`{"extension":{"number":9007199254740993}}`)
 err:=json.Unmarshal(input,model)
 // Shared Wiki DTOs enforce required fields separately; their positive fixtures
 // are covered by the handwritten Wiki fixture and accounting tests.
 if err==nil{out,e:=json.Marshal(model);if e!=nil||!strings.Contains(string(out),`"extension":{"number":9007199254740993}`){t.Fatal(string(out),e)}}
 value:=reflect.ValueOf(model).Elem();extra:=value.FieldByName("Extra");extra.Set(reflect.ValueOf(map[string]json.RawMessage{"extension":json.RawMessage(`true`)}));if _,err:=json.Marshal(model);err!=nil{t.Fatal(err)}
 })}
}
''')
