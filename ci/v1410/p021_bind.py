#!/usr/bin/env python3
from lab_api import *
import hashlib
admin,tenant=init()
installation=next(e['installation'] for e in api('GET','/api/v1/plugin/catalog',admin) if e['id']=='indevolt-local')
assert installation['state']=='enabled'
plugin=api('GET','/api/v1/service/plugin/info',tenant,query={'service_identifier':'indevolt-local'})
pid=plugin['id']
form=api('GET','/api/v1/service/access/voucher/form',tenant,query={'service_plugin_id':pid})
assert 'profile' in json.dumps(form)
state={}
for task,profile,mode,port,expected,recovery in [
    ('BATTERY','battery','none',8080,{'battery_power_raw_w':-250,'soc_percent':65,'battery_discharge_energy_kwh':123.5},{'battery_power_raw_w':0,'soc_percent':66,'battery_discharge_energy_kwh':124.25}),
    ('GRID','grid','digest',8081,{'grid_power_w':-225,'ac_input_power_w':125,'ac_output_power_w':350,'ac_input_energy_kwh':78.5},{'grid_power_w':0,'ac_input_power_w':0,'ac_output_power_w':0,'ac_input_energy_kwh':79.25})]:
    number='indevolt-'+hashlib.sha256(('TP819-P021-LAB-SN\x00'+profile).encode()).hexdigest()[:32]
    name='TP819-LAB-P021-'+task
    cfg={'host':'172.31.219.240','port':port,'profile':profile,'auth_mode':mode,'interval_seconds':5,'timeout_seconds':4}
    if mode=='digest': cfg.update(user='fixture-user',password='fixture-password')
    voucher=json.dumps(cfg)
    aid=api('POST','/api/v1/service/access',tenant,{'name':name,'service_plugin_id':pid,'voucher':voucher})['id']
    records=api('GET','/api/v1/service/access/device/list',tenant,query={'voucher':voucher,'page':1,'page_size':10})['list']
    assert len(records)==1
    d=records[0];pc=json.loads(d['protocol_config'])
    assert d['device_number']==number==pc['device_number'] and pc['remote_id']==number and not d.get('is_bind',False)
    template=api('POST','/api/v1/device/template',tenant,{'name':name,'description':'synthetic read-only Indevolt test'})
    if isinstance(template,dict) and template.get('id'):
        tid=template['id']
    else:
        hits=[x for x in api('GET','/api/v1/device/template',tenant,query={'name':name,'page':1,'page_size':10})['list'] if x.get('name')==name]
        assert len(hits)==1
        tid=hits[0]['id']
    units={'battery_power_raw_w':'W','soc_percent':'%','battery_discharge_energy_kwh':'kWh','grid_power_w':'W','ac_input_power_w':'W','ac_output_power_w':'W','ac_input_energy_kwh':'kWh'}
    for k in expected:
        api('POST','/api/v1/device/model/telemetry',tenant,{'data_identifier':k,'data_name':k,'unit':units[k],'data_type':'Number','read_write_flag':'R','description':'Synthetic fixture field','device_template_id':tid})
    cid=api('POST','/api/v1/device_config',tenant,{'name':name+'-config','device_type':'1','protocol_type':'MQTT','device_conn_type':'B','device_template_id':tid})['id']
    result=api('POST','/api/v1/device/service/access/batch',tenant,{'service_access_id':aid,'device_list':[{'device_name':name,'device_number':number,'device_config_id':cid,'protocol_config':d['protocol_config']}]})
    if isinstance(result,list) and len(result)==1:
        bound=result[0]
    else:
        hits=[r for r in api('GET','/api/v1/device/list',tenant,query={'name':name,'page':1,'page_size':10})['list'] if r.get('name')==name]
        assert len(hits)==1
        bound=hits[0]
    state[task]={'device_id':bound['id'],'device_number':number,'voucher':voucher,'expected':expected,'recovery':recovery}
    save_private('p021-bound-ids.json',state)
assert state['BATTERY']['device_id']!=state['GRID']['device_id']
print('BIND COMPLETE')
