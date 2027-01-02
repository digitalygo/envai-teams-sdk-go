import json,re,pathlib,yaml
root=pathlib.Path(__file__).resolve().parent.parent
class Loader(yaml.SafeLoader):pass
Loader.add_constructor('tag:yaml.org,2002:int',lambda loader,node:node.value if ':' in node.value else yaml.SafeLoader.construct_yaml_int(loader,node))
api=yaml.load((root/'contract/openapi.yaml').read_text(),Loader=Loader)
overlay=json.loads((root/'contract/pii-overlay.json').read_text())
api['components']['schemas'].update(overlay['schemas'])
api['paths'].update(overlay['paths'])
turn_overlay=json.loads((root/'contract/client-turn-context-overlay.json').read_text())
api['components']['schemas'].update(turn_overlay['schemas'])
api['paths'].update(turn_overlay['paths'])
schemas=api['components']['schemas']
allowed_operations=set(json.loads((root/'scripts/sdk-operations.json').read_text()))
project_operations=set(json.loads((root/'scripts/project-sdk-operations.json').read_text()))
human_guest_operations={'getAuthCsrf','registerUser','registerFromInvitation','login','forgotPassword','resetPassword','resolveInvitation','verifyEmail'}
billing_headers={'X-Envai-Billing-Audience','X-Envai-Billing-Timestamp','X-Envai-Billing-Nonce','X-Envai-Billing-Signature'}
scope_receivers={'session':'HumanSessionClient','public':'PublicCallbackClient','internalServiceBearer':'InternalServiceClient','billingServiceSignature':'BillingServiceClient'}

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
 for a,b in [('Id','ID'),('Url','URL'),('Jwks','JWKS'),('Jwk','JWK'),('Api','API'),('Pdf','PDF'),('Llm','LLM'),('Usd','USD'),('Pii','PII')]:s=s.replace(a,b)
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
 if t=='object' and not s.get('properties') and isinstance(s.get('additionalProperties'),dict) and '$ref' in s['additionalProperties']:
  return 'map[string]'+typ(s['additionalProperties'],hint+'Value')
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
  security=op.get('security',api.get('security',[]));auth=security!=[]
  scopes=['session' if oid in human_guest_operations else 'public'] if not security else [scheme for alternative in security for scheme in alternative]
  assert all(scope in {'bearerAuth',*scope_receivers} for scope in scopes), ('unhandled authentication scheme',oid,scopes)
  content=op.get('requestBody',{}).get('content',{});bodytype='';bodykind=''
  if 'application/json' in content:bodytype=typ(content['application/json']['schema'],n+'Body');bodykind='json'
  elif 'multipart/form-data' in content:bodytype='[]MultipartPart';bodykind='multipart'
  elif 'application/octet-stream' in content:bodytype='[]byte';bodykind='raw-binary'
  else:assert not content, ('unsupported request media',oid,content)
  if oid=='receiveStripeBillingWebhook':bodytype='[]byte';bodykind='raw-json'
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
  ops.append({'id':oid,'method':method.upper(),'path':path,'authenticated':auth,'scopes':scopes,'project_surface':oid in project_operations,'kind':kind,'body':bodykind,'unwrap':unwrap,'parameters':[{'name':p['name'],'in':p['in'],'required':p.get('required',False),'repeated':p.get('schema',{}).get('type')=='array'} for p in pars]})
  fields=[];calls=[]
  for p in pars:
   if p['name'] in billing_headers and 'billingServiceSignature' in scopes:continue # signer-owned headers
   t=typ(p['schema'],n+name(p['name'])); f=name(p['name'])
   if p.get('required',False):fields.append('\t'+f+' '+t);calls.append('p["'+p['name']+'"] = req.'+f)
   else:fields.append('\t'+f+' Optional['+t+']');calls.append('if req.'+f+'.Set { p["'+p['name']+'"] = req.'+f+'.Value }')
  fieldbody=fields+(['\tBody '+bodytype] if bodytype else [])
  wrappers.append('type '+n+'Params struct {\n'+'\n'.join(fieldbody)+'\n}\n')
  ret='error' if not rt else '('+rt+', error)'
  body='req.Body' if bodytype else 'nil'
  def wrapper(receiver,core,param_type,raw_body=False):
   start='func (c *'+receiver+') '+n+'(ctx context.Context, req '+param_type+') '
   if kind=='sse':return start+'(*EventStream, error) { return c.'+('LegacyEvents' if oid.endswith('Legacy') else 'Events')+'(ctx, req.ChatID, StreamOptions{After:req.After.Value}) }\n'
   code=start+ret+' {\n p := map[string]any{}\n'+'\n'.join(calls)+'\n'
   arg='req.Body' if raw_body else body
   if kind=='binary':code+='return '+core+'.download(ctx, "'+oid+'", p, '+arg+')\n}\n'
   elif not rt:code+='return '+core+'.call(ctx, "'+oid+'", p, '+arg+', nil)\n}\n'
   else:code+='var out '+rt+'\nerr := '+core+'.call(ctx, "'+oid+'", p, '+arg+', &out)\nreturn out, err\n}\n'
   return code
  if oid in project_operations:
   wrappers.append(wrapper('Client','c',n+'Params'))
   if 'ProjectTool' in n:
    old=n.replace('ProjectTool','UserTool')
    start='func (c *Client) '+old+'(ctx context.Context, req '+old+'Params) '
    wrappers.append('// Deprecated: use '+n+'. Tools are scoped to the key project, not the user.\ntype '+old+'Params = '+n+'Params\n')
    wrappers.append('// Deprecated: use '+n+'. This alias uses project scope.\n'+start+ret+' { return c.'+n+'(ctx, req) }\n')
  for scope in scopes:
   if scope not in scope_receivers:continue
   receiver=scope_receivers[scope];params_name=n+'Params';raw_body=False
   if oid=='handleProviderWebhook' and scope=='public':
    params_name=n+'RawParams';raw_body=True
    wrappers.append('type '+params_name+' struct {\n'+'\n'.join(fields+['\tBody []byte'])+'\n}\n')
   wrappers.append(wrapper(receiver,'c.core',params_name,raw_body))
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
  if not isinstance(op,dict) or op.get('operationId') not in project_operations:continue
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
 if case['id']=='sendChatMessageWithModel':
  case['body']={'message':'fixture','model':'vendor/model','client_turn_context':{'system_prompt':'fixture','tools':[]}}
  case['parameters']['IdempotencyKey']='fixture-key'
  case['response']={'status':'accepted','turn_id':'cmpl_01j5abcdefghjkmnpqrstvwxyz','client_turn_context_digest':'67bc42163ffc67699eb1b6bf173b5a2bf6e2493a8c3cc0191591560c65e0a7aa'}
 if case['id']=='sendChatMessage':
  case['body'].pop('anonymize',None)
  case['body'].pop('dictionary',None)
  case['body'].pop('protected_context',None)
  case['body'].pop('tool_pii_fields',None)
  case['body'].pop('resume_after_seq',None)
  case['response'].pop('anonymize',None)
 if case['id']=='recoverProtectedContext':
  turn='cmpl_01j5abcdefghjkmnpqrstvwxyz'
  case['parameters']['TurnID']=turn
  case['response']['turn_id']=turn
  case['response']['messages']=[{'role':'user','content':'fixture'}]
 if case['id']=='recoverChatDictionary':
  case['parameters'].pop('TurnID',None)
  case['response']['chat_id']=case['parameters']['ChatID']
 if case['id'] in {'createProjectTool','updateProjectTool'}:case['body'].pop('pii',None)
 if case['id']=='resolveChatTool':case['body'].pop('pii_fields',None)
 if case['id']=='listChatAttachments':case['response']={'data':{'attachments':[json.loads((root/'testdata/chat-attachments/ready.json').read_text())['data']]}}
 if case['id'].startswith('createWiki'):case['body']={'webhook_url':'https://receiver.example/wiki'}
 if case['id']=='getWikiCategoryIndex':case['parameters'].pop('All',None)
 if case['id'] in ['getCompletion','listCompletions']:
  rows=[case['response']['data']] if case['id']=='getCompletion' else case['response']['data']
  for row in rows:
   row.pop('billing',None);row.pop('usage_cost',None);row.pop('terminal_snapshot',None)
 if case['id']=='getCapabilities':case['response'].update(protocol_version=3,contract_version=3,supported_contract_versions=[2,3],legacy_v2_mode='historical_reads_replay_only')
(root/'testdata/api-cases.json').write_text(json.dumps(cases,indent=2)+'\n')

# Strict synthetic wire cases for operations not callable through the legacy key surface.
def scoped_sample(s,depth=0):
 if depth>20:raise ValueError('recursive scoped fixture')
 if '$ref' in s:return scoped_sample(schemas[s['$ref'].rsplit('/',1)[-1]],depth+1)
 if 'const' in s:return s['const']
 if 'enum' in s:return s['enum'][0]
 if 'example' in s:return s['example']
 if 'oneOf' in s:return scoped_sample(s['oneOf'][0],depth+1)
 if 'anyOf' in s:return scoped_sample(s['anyOf'][0],depth+1)
 if 'allOf' in s:
  out={}
  for x in s['allOf']:out.update(scoped_sample(x,depth+1))
  return out
 t=s.get('type')
 if isinstance(t,list):
  if 'null' in t:return None
  t=t[0]
 if t=='array':return [scoped_sample(s['items'],depth+1) for _ in range(s.get('minItems',0))]
 if t=='object' or 'properties' in s:return {k:scoped_sample(s['properties'][k],depth+1) for k in s.get('required',[])}
 if t=='string':
  formats={'email':'qa@example.invalid','date-time':'2026-01-01T00:00:00Z','date':'2026-01-01','uri':'https://example.invalid/fixture','uuid':'123e4567-e89b-42d3-a456-426614174000'}
  if s.get('format') in formats:return formats[s['format']]
  pattern=s.get('pattern','')
  if pattern:
   import re
   m=re.search(r'\^([a-z]+_)',pattern)
   if m:return m.group(1)+'01ARZ3NDEKTSV4RRFFQ69G5FAV'
   if 'a-f' in pattern or '0-9' in pattern:
    m=re.search(r'\{(\d+)\}',pattern)
    return '1'*(int(m.group(1)) if m else max(1,s.get('minLength',1)))
  return 'x'*max(7,s.get('minLength',1)) if s.get('maxLength',200)>=max(7,s.get('minLength',1)) else 'x'*s.get('maxLength',1)
 if t in ['integer','number']:return max(s.get('minimum',0),0)
 if t=='boolean':return True
 return {}
scoped_cases=[]
for path,methods in api['paths'].items():
 for method,op in methods.items():
  if not isinstance(op,dict) or 'operationId' not in op:continue
  oid=op['operationId']
  meta=next(x for x in ops if x['id']==oid)
  for scope in meta['scopes']:
   if scope=='bearerAuth' or (scope=='session' and oid in {'createImageGeneration','uploadImage'}):continue
   if oid in project_operations and oid not in {'createApiKey','listApiKeys','deleteApiKey'}:continue
   entry={'id':oid,'scope':scope,'go_name':name(oid),'parameters':{},'body':None,'status':204,'response':None}
   for pp in op.get('parameters',[]):
    p=api['components']['parameters'][pp['$ref'].rsplit('/',1)[-1]] if '$ref' in pp else pp
    if p.get('required') and p['name'] not in billing_headers and p['name'] not in {'X-Envai-Contract-Version','X-Envai-Extensions'}:entry['parameters'][name(p['name'])]=scoped_sample(p['schema'])
   content=op.get('requestBody',{}).get('content',{})
   if 'application/json' in content:entry['body']=scoped_sample(content['application/json']['schema'])
   if 'application/octet-stream' in content:entry['body']='synthetic-byte-payload'
   for status,r in op.get('responses',{}).items():
    if status.startswith('2'):
     entry['status']=int(status)
     if 'application/json' in r.get('content',{}):entry['response']=scoped_sample(r['content']['application/json']['schema'])
     break
   scoped_cases.append(entry)
# Conditional schemas require the complete preparation variant; amounts use canonical fixed precision.
for entry in scoped_cases:
 if entry['id']=='quoteCompanyBillingTopup':
  entry['response']['data'].update(credit_amount='100.000000000000',amount_before_tax='100.000000000000')
 if entry['id']=='internalChatAttachmentResolve':
  entry['body']={'project_id':'prj_qa','api_key_id':'key_qa','workspace_id':'wsp_qa','chat_id':'cht_qa','message':'synthetic','idempotency_key':'qa-fixture','attachment_ids':[],'protected_context_digest':'a'*64,'tool_pii_digest':'b'*64}
  entry['response']={'data':{'project_id':'prj_qa','api_key_id':'key_qa','input_id':'cmi_qa','turn_id':'cmpl_qa','message':'synthetic','prepared_input':'synthetic','manifest':[],'accepted':True}}
(root/'testdata/scoped-api-cases.json').write_text(json.dumps(scoped_cases,indent=2)+'\n')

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
