import http from 'k6/http';
import {check,sleep} from 'k6';
export const options={vus:Number(__ENV.VUS||20),duration:__ENV.DURATION||'30s',summaryTrendStats:['avg','min','med','p(50)','p(95)','p(99)','max']};
const base=__ENV.BASE_URL||'http://127.0.0.1:8088';
export default function(){
  const r=http.get(`${base}/api/resource`,{headers:{'X-Demo-Client':`k6-${__VU%5}`}});
  check(r,{'accepted or rate limited':x=>x.status===200||x.status===429});
  sleep(0.1);
}
