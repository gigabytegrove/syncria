package main

import (
 "bufio"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "regexp"
 "os"
 "path/filepath"
 "runtime"
 "strconv"
 "sync"
 "strings"
 "time"
)


const latestReleaseAPI = "https://api.github.com/repos/gigabytegrove/syncria/releases/latest"
const publicLatestURL = "https://github.com/gigabytegrove/syncria/releases/latest"
const publicReleaseBase = "https://github.com/gigabytegrove/syncria/releases/"
const maxReleaseBinary int64 = 70 << 20
const maxReleaseChecksums int64 = 1 << 20

type releaseAsset struct {
 Name string `json:"name"`
 URL string `json:"browser_download_url"`
 State string `json:"state"`
 Size int64 `json:"size"`
 Digest string `json:"digest"`
}
type releaseInfo struct {
 Tag string `json:"tag_name"`
 Draft bool `json:"draft"`
 Prerelease bool `json:"prerelease"`
 Assets []releaseAsset `json:"assets"`
}

// Share connections across metadata and downloads, without sharing API
// credentials with the public download hosts.
var updaterTransport http.RoundTripper = func() http.RoundTripper {
 t := http.DefaultTransport.(*http.Transport).Clone()
 t.TLSClientConfig = postQuantumTLS(t.TLSClientConfig)
 t.TLSHandshakeTimeout = 15*time.Second
 t.ResponseHeaderTimeout = 30*time.Second
 return t
}()
var stableVersionPattern = regexp.MustCompile(`^v?([0-9]+)\.([0-9]+)\.([0-9]+)package main

import (
 "bufio"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "regexp"
 "os"
 "path/filepath"
 "runtime"
 "strconv"
 "sync"
 "strings"
 "time"
)

)
var releaseDigestPattern = regexp.MustCompile(`^sha256:[a-f0-9]{64}package main

import (
 "bufio"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "regexp"
 "os"
 "path/filepath"
 "runtime"
 "strconv"
 "sync"
 "strings"
 "time"
)

)


// githubRetryAfter honors secondary limits and primary rate-limit reset headers.
func githubRetryAfter(resp *http.Response) time.Duration {
 // A generic 403 is not a rate limit. In particular a revoked optional
 // GitHub token can return 403. Treating it as a one-hour cooldown prevents
 // anonymous fallback and poisons every subsequent update check.
 if resp.StatusCode!=http.StatusForbidden && resp.StatusCode!=http.StatusTooManyRequests{return 0}
 limited:=resp.StatusCode==http.StatusTooManyRequests||resp.Header.Get("X-RateLimit-Remaining")=="0"
 seconds,hasRetry:=strconv.Atoi(resp.Header.Get("Retry-After"))
 if hasRetry==nil && seconds>0 {limited=true}
 if !limited{return 0}
 wait:=time.Duration(0)
 if hasRetry==nil && seconds>0 {wait=time.Duration(seconds)*time.Second}
 if reset,err:=strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"),10,64);err==nil&&resp.Header.Get("X-RateLimit-Remaining")=="0"{
  until:=time.Until(time.Unix(reset,0));if until>wait{wait=until}
 }
 if wait<=0 {wait=time.Minute}
 if wait>24*time.Hour{wait=24*time.Hour}
 return wait
}
var githubThrottle struct {
 sync.Mutex
 until time.Time
}
func githubBlockedUntil() time.Time {
 githubThrottle.Lock()
 defer githubThrottle.Unlock()
 return githubThrottle.until
}
func recordGitHubThrottle(resp *http.Response){
 wait:=githubRetryAfter(resp)
 if wait<=0{return}
 githubThrottle.Lock()
 until:=time.Now().Add(wait)
 if until.After(githubThrottle.until){githubThrottle.until=until}
 githubThrottle.Unlock()
}
func releaseRequest(ctx context.Context, endpoint, accept string) (*http.Response,error) {
 request:=func(token string)(*http.Response,error){
  req,err:=http.NewRequestWithContext(ctx,http.MethodGet,endpoint,nil);if err!=nil{return nil,err}
  req.Header.Set("Accept",accept)
  req.Header.Set("User-Agent","Syncria-Updater/"+appVersion)
  if token!=""{req.Header.Set("Authorization","Bearer "+token)}
  return (&http.Client{Transport:updaterTransport,Timeout:30*time.Second}).Do(req)
 }
 if until:=githubBlockedUntil();time.Now().Before(until){
  return nil,fmt.Errorf("GitHub API cooldown active until %s",until.Format(time.RFC3339))
 }
 token:=strings.TrimSpace(os.Getenv("SYNCRIA_GITHUB_TOKEN"))
 resp,err:=request(token)
 if err!=nil{return nil,err}
 // An invalid or insufficiently scoped optional token must not prevent
 // access to a publicly readable Syncria release. Retry once anonymously.
 if token!="" && (resp.StatusCode==http.StatusUnauthorized || resp.StatusCode==http.StatusForbidden) {
  resp.Body.Close()
  resp,err=request("")
  if err!=nil{return nil,err}
 }
 recordGitHubThrottle(resp)
 return resp,nil
}
func githubAPIError(resp *http.Response, operation string) error {
 var body struct{Message string `json:"message"`}
 _=json.NewDecoder(io.LimitReader(resp.Body,4096)).Decode(&body)
 detail:=strings.TrimSpace(body.Message)
 if resp.StatusCode==http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining")=="0" {
  detail="GitHub API rate limit reached; waiting for the reset window"
 }
 if resp.StatusCode==http.StatusTooManyRequests{detail="GitHub API throttled requests"}
 if detail==""{return fmt.Errorf("%s returned HTTP %d",operation,resp.StatusCode)}
 return fmt.Errorf("%s returned HTTP %d: %s",operation,resp.StatusCode,detail)
}
func versionParts(tag string)([3]int,bool){
 var p [3]int
 parts:=stableVersionPattern.FindStringSubmatch(tag)
 if parts==nil{return p,false}
 for i:=0;i<3;i++{
  n,err:=strconv.Atoi(parts[i+1]);if err!=nil{return p,false};p[i]=n
 }
 return p,true
}
func newerVersion(a,b string)bool{
 x,ok:=versionParts(a);if !ok{return false}
 y,ok:=versionParts(b);if !ok{return true}
 for i:=0;i<3;i++{if x[i]!=y[i]{return x[i]>y[i]}}
 return false
}
func publicAssetURL(tag,name string) string {
 return publicReleaseBase+"download/"+tag+"/"+name
}
func validReleaseAsset(r releaseInfo,name string)(releaseAsset,error){
 var result releaseAsset
 count:=0
 for _,a:=range r.Assets {
  if a.Name!=name{continue}
  count++
  result=a
 }
 limit:=maxReleaseBinary
 if name=="SHA256SUMS"{limit=maxReleaseChecksums}
 if count!=1||result.State!="uploaded"||result.Size<=0||result.Size>limit{
  return releaseAsset{},fmt.Errorf("%s has no complete %s asset",r.Tag,name)
 }
 if result.URL!=publicAssetURL(r.Tag,name){
  return releaseAsset{},fmt.Errorf("%s has an unexpected public download URL",name)
 }
 if result.Digest!=""&&!releaseDigestPattern.MatchString(result.Digest){
  return releaseAsset{},fmt.Errorf("%s has an invalid published digest",name)
 }
 return result,nil
}
func validateRelease(r releaseInfo)error{
 if _,ok:=versionParts(r.Tag);!ok||r.Draft||r.Prerelease{
  return errors.New("GitHub did not return a stable published release")
 }
 for _,name:=range []string{assetName(),"SHA256SUMS"}{
  if _,err:=validReleaseAsset(r,name);err!=nil{return err}
 }
 return nil
}
func publicDownloadClient() *http.Client {
 return &http.Client{Transport:updaterTransport,Timeout:15*time.Minute,CheckRedirect:func(req *http.Request,via []*http.Request)error{
  if len(via)>=8{return errors.New("too many release download redirects")}
  if req.URL.Scheme!="https"||req.URL.User!=nil||req.URL.Port()!=""{
   return errors.New("unsafe release download redirect")
  }
  switch req.URL.Hostname(){
  case "github.com","release-assets.githubusercontent.com","objects.githubusercontent.com","github-releases.githubusercontent.com":
  default:return errors.New("unexpected release download host")
  }
  req.Header.Del("Authorization")
  return nil
 }}
}
func publicAssetRequest(ctx context.Context,method,endpoint string)(*http.Response,error){
 parsed,err:=url.Parse(endpoint)
 if err!=nil||parsed.Scheme!="https"||parsed.Host!="github.com"||parsed.User!=nil||
    parsed.RawQuery!=""||parsed.Fragment!=""||!strings.HasPrefix(parsed.Path,"/gigabytegrove/syncria/releases/download/"){
  return nil,errors.New("unexpected public release asset URL")
 }
 parts:=strings.Split(strings.TrimPrefix(parsed.Path,"/gigabytegrove/syncria/releases/download/"),"/")
 if len(parts)!=2{return nil,errors.New("invalid release asset path")}
 if _,ok:=versionParts(parts[0]);!ok||(parts[1]!=assetName()&&parts[1]!="SHA256SUMS"){
  return nil,errors.New("unexpected release asset name or version")
 }
 req,err:=http.NewRequestWithContext(ctx,method,endpoint,nil);if err!=nil{return nil,err}
 req.Header.Set("Accept","application/octet-stream")
 req.Header.Set("User-Agent","Syncria-Updater/"+appVersion)
 return publicDownloadClient().Do(req)
}
// The public latest-release redirect is independent of the REST API quota.
// Accept only the repository's exact stable release tag and require the
// checksum manifest plus a nonempty platform asset before advertising it.
func publicLatestRelease(ctx context.Context)(releaseInfo,error){
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,publicLatestURL,nil);if err!=nil{return releaseInfo{},err}
 req.Header.Set("User-Agent","Syncria-Updater/"+appVersion)
 client:=&http.Client{Transport:updaterTransport,Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 resp,err:=client.Do(req);if err!=nil{return releaseInfo{},err}
 defer resp.Body.Close()
 if resp.StatusCode<300||resp.StatusCode>=400{return releaseInfo{},fmt.Errorf("public latest release lookup HTTP %d",resp.StatusCode)}
 target,err:=resp.Location();if err!=nil{return releaseInfo{},err}
 prefix:="/gigabytegrove/syncria/releases/tag/"
 if target.Scheme!="https"||target.Host!="github.com"||target.User!=nil||target.RawQuery!=""||target.Fragment!=""||!strings.HasPrefix(target.Path,prefix){
  return releaseInfo{},errors.New("unexpected latest release redirect")
 }
 tag:=strings.TrimPrefix(target.Path,prefix)
 if _,ok:=versionParts(tag);!ok{return releaseInfo{},errors.New("public latest release is not a stable version")}
 sumsURL:=publicAssetURL(tag,"SHA256SUMS")
 sums,err:=publicAssetRequest(ctx,http.MethodGet,sumsURL);if err!=nil{return releaseInfo{},err}
 defer sums.Body.Close()
 if sums.StatusCode!=http.StatusOK||strings.Contains(sums.Header.Get("Content-Type"),"json")||strings.Contains(sums.Header.Get("Content-Type"),"text/html"){
  return releaseInfo{},fmt.Errorf("public checksum download HTTP %d or unexpected content",sums.StatusCode)
 }
 data,err:=io.ReadAll(io.LimitReader(sums.Body,maxReleaseChecksums+1));if err!=nil{return releaseInfo{},err}
 if len(data)==0||int64(len(data))>maxReleaseChecksums{return releaseInfo{},errors.New("invalid public checksum manifest size")}
 if _,err:=expectedChecksum(data,assetName());err!=nil{return releaseInfo{},err}
 binaryURL:=publicAssetURL(tag,assetName())
 binary,err:=publicAssetRequest(ctx,http.MethodHead,binaryURL);if err!=nil{return releaseInfo{},err}
 defer binary.Body.Close()
 if binary.StatusCode!=http.StatusOK||binary.ContentLength<=0||binary.ContentLength>maxReleaseBinary{
  return releaseInfo{},fmt.Errorf("public platform asset not ready (HTTP %d, size %d)",binary.StatusCode,binary.ContentLength)
 }
 digest:=sha256.Sum256(data)
 return releaseInfo{Tag:tag,Assets:[]releaseAsset{
  {Name:"SHA256SUMS",URL:sumsURL,State:"uploaded",Size:int64(len(data)),Digest:"sha256:"+hex.EncodeToString(digest[:])},
  {Name:assetName(),URL:binaryURL,State:"uploaded",Size:binary.ContentLength},
 }},nil
}
func latestRelease(ctx context.Context)(releaseInfo,error){
 resp,err:=releaseRequest(ctx,latestReleaseAPI,"application/vnd.github+json")
 if err==nil{
  if resp.StatusCode==http.StatusOK{
   defer resp.Body.Close()
   var r releaseInfo
   if err=json.NewDecoder(io.LimitReader(resp.Body,2<<20)).Decode(&r);err!=nil{return r,err}
   return r,validateRelease(r)
  }
  err=githubAPIError(resp,"GitHub stable release lookup")
  resp.Body.Close()
 }
 // An API cooldown or service failure does not prevent public downloads.
 // Never bypass explicit draft/prerelease or incomplete release metadata.
 fallback,publicErr:=publicLatestRelease(ctx)
 if publicErr!=nil{return releaseInfo{},fmt.Errorf("%v; public release fallback: %w",err,publicErr)}
 return fallback,validateRelease(fallback)
}
func assetName()string{return "syncria-"+runtime.GOOS+"-"+runtime.GOARCH+func()string{if runtime.GOOS=="windows"{return ".exe"};return ""}()}
func assetFor(r releaseInfo,name string)(releaseAsset,bool){for _,a:=range r.Assets{if a.Name==name{return a,true}};return releaseAsset{},false}
// downloadAssetWithProgress exposes actual received bytes and Content-Length;
// no extrapolation is used if the server omits the total size.
func downloadAssetWithProgress(ctx context.Context,a releaseAsset,dst string,onBytes func(int64,int64)) error {

 if a.URL==""{return errors.New("release asset has no public download URL")}
 resp,err:=publicAssetRequest(ctx,http.MethodGet,a.URL);if err!=nil{return err};defer resp.Body.Close()
 if resp.StatusCode!=200{return fmt.Errorf("asset download HTTP %d",resp.StatusCode)}
 contentType:=strings.ToLower(resp.Header.Get("Content-Type"))
 if strings.Contains(contentType,"json")||strings.Contains(contentType,"text/html"){return errors.New("GitHub returned metadata or HTML instead of a release asset")}
 limit:=maxReleaseBinary
 if a.Name=="SHA256SUMS"{limit=maxReleaseChecksums}
 if a.Size<=0||a.Size>limit||resp.ContentLength>limit||(resp.ContentLength>0&&resp.ContentLength!=a.Size){
  return errors.New("release asset size differs from published metadata")
 }
 out,err:=os.OpenFile(dst,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if err!=nil{return err}
 digest:=sha256.New()
 buf:=make([]byte,128*1024)
 var received int64
 last:=time.Time{}
 total:=a.Size
 if onBytes!=nil{onBytes(0,total)}
 for {
  n,readErr:=resp.Body.Read(buf)
  if n>0{
   received+=int64(n)
   if received>limit||received>a.Size{out.Close();return errors.New("release asset exceeds published size")}
   if _,err=out.Write(buf[:n]);err!=nil{out.Close();return err}
   _,_=digest.Write(buf[:n])
   if onBytes!=nil&&time.Since(last)>250*time.Millisecond{onBytes(received,total);last=time.Now()}
  }
  if readErr==io.EOF{break}
  if readErr!=nil{out.Close();return readErr}
 }
 if onBytes!=nil{onBytes(received,total)}
 if total>0&&received!=total{out.Close();return fmt.Errorf("download incomplete: received %d of %d bytes",received,total)}
 if received==0{out.Close();return errors.New("downloaded release asset is empty")}
 if a.Digest!=""&&a.Digest!="sha256:"+hex.EncodeToString(digest.Sum(nil)){out.Close();return errors.New("published release asset digest mismatch")}
 if err=out.Sync();err!=nil{out.Close();return err}
 return out.Close()
}
func downloadAsset(ctx context.Context,a releaseAsset,dst string) error {
 return downloadAssetWithProgress(ctx,a,dst,nil)
}
func expectedChecksum(b []byte,name string)(string,error){
 sc:=bufio.NewScanner(strings.NewReader(string(b)))
 result:=""
 for sc.Scan(){
  p:=strings.Fields(sc.Text())
  if len(p)!=2||strings.TrimPrefix(p[1],"*")!=name{continue}
  if result!=""{return "",fmt.Errorf("duplicate SHA256 for %s",name)}
  if len(p[0])!=64{return "",fmt.Errorf("invalid SHA256 for %s",name)}
  if _,err:=hex.DecodeString(p[0]);err!=nil{return "",fmt.Errorf("invalid SHA256 for %s",name)}
  result=strings.ToLower(p[0])
 }
 if err:=sc.Err();err!=nil{return "",err}
 if result==""{return "",fmt.Errorf("no valid SHA256 for %s",name)}
 return result,nil
}
type updateBinaryProgress func(phase string, downloaded,total int64)
func updateBinary(ctx context.Context, dir string, r releaseInfo)(string,error){return updateBinaryWithProgress(ctx,dir,r,nil)}
func updateBinaryWithProgress(ctx context.Context, dir string, r releaseInfo,progress updateBinaryProgress)(string,error){
 if err:=validateRelease(r);err!=nil{return "",err}
 binary,err:=validReleaseAsset(r,assetName());if err!=nil{return "",err}
 sums,err:=validReleaseAsset(r,"SHA256SUMS");if err!=nil{return "",err}
 base:=filepath.Join(dir,"runtime");if err:=os.MkdirAll(base,0700);err!=nil{return "",err}
 tmpSum,err:=os.CreateTemp(base,".checksums-");if err!=nil{return "",err};sumPath:=tmpSum.Name();tmpSum.Close();os.Remove(sumPath);defer os.Remove(sumPath)
 if progress!=nil{progress("manifest",0,0)}
 if err=downloadAsset(ctx,sums,sumPath);err!=nil{return "",err}
 sumData,err:=os.ReadFile(sumPath);if err!=nil{return "",err}
 want,err:=expectedChecksum(sumData,binary.Name);if err!=nil{return "",err}
 tmp,err:=os.CreateTemp(base,".binary-");if err!=nil{return "",err};path:=tmp.Name();tmp.Close();os.Remove(path);defer os.Remove(path)
 if err=downloadAssetWithProgress(ctx,binary,path,func(downloaded,total int64){if progress!=nil{progress("downloading",downloaded,total)}});err!=nil{return "",err}
 if progress!=nil{progress("verifying",0,0)}
 f,err:=os.Open(path);if err!=nil{return "",err}
 fileInfo,err:=f.Stat();if err!=nil{f.Close();return "",err}
 hash:=sha256.New()
 chunk:=make([]byte,128*1024)
 var hashed int64
 lastProgress:=time.Time{}
 for {
  n,readErr:=f.Read(chunk)
  if n>0{
   if _,err=hash.Write(chunk[:n]);err!=nil{f.Close();return "",err}
   hashed+=int64(n)
   if progress!=nil&&(time.Since(lastProgress)>120*time.Millisecond||hashed==fileInfo.Size()){
    progress("verifying",hashed,fileInfo.Size())
    lastProgress=time.Now()
   }
  }
  if readErr==io.EOF{break}
  if readErr!=nil{f.Close();return "",readErr}
 }
 if err=f.Close();err!=nil{return "",err}
 if hashed!=fileInfo.Size(){return "",errors.New("Verification stopped before all binary bytes were hashed")}
 if hex.EncodeToString(hash.Sum(nil))!=want{return "",errors.New("download checksum mismatch; update rejected")}
 if progress!=nil{progress("staging",-1,-1)}
 if err=installVerifiedManualBinary(path,base);err!=nil{return "",err}
 return filepath.Join(base,"current"),nil
}

func rollbackBinary(dir string)(string,error){
 base:=filepath.Join(dir,"runtime");ext:="";if runtime.GOOS=="windows"{ext=".exe"}
 current:=filepath.Join(base,"current"+ext);previous:=filepath.Join(base,"previous"+ext)
 if _,err:=os.Stat(previous);err!=nil{return "",errors.New("no previous binary available")}
 old:=filepath.Join(base,".rollback-"+ext);os.Remove(old)
 if err:=os.Rename(current,old);err!=nil{return "",err}
 if err:=os.Rename(previous,current);err!=nil{os.Rename(old,current);return "",err}
 os.Rename(old,previous);return current,nil
}
