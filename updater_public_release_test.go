package main

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)
type updaterRoundTripFunc func(*http.Request)(*http.Response,error)
func (f updaterRoundTripFunc) RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func updaterFixture(t *testing.T, f updaterRoundTripFunc){
 t.Helper()
 old:=updaterTransport;updaterTransport=f
 githubThrottle.Lock();until:=githubThrottle.until;githubThrottle.until=time.Time{};githubThrottle.Unlock()
 t.Cleanup(func(){updaterTransport=old;githubThrottle.Lock();githubThrottle.until=until;githubThrottle.Unlock()})
 t.Setenv("SYNCRIA_GITHUB_TOKEN","")
}
func updaterResponse(r *http.Request,code int,body string)*http.Response{
 h:=make(http.Header)
 h.Set("Content-Type","application/octet-stream")
 return &http.Response{StatusCode:code,Header:h,Body:io.NopCloser(strings.NewReader(body)),ContentLength:int64(len(body)),Request:r}
}
func updaterReleaseFixture(tag,body string) (releaseInfo,string){
 hash:=sha256.Sum256([]byte(body))
 manifest:=hex.EncodeToString(hash[:])+"  "+assetName()+"\n"
 sums:=sha256.Sum256([]byte(manifest))
 return releaseInfo{Tag:tag,Assets:[]releaseAsset{
  {Name:assetName(),URL:publicAssetURL(tag,assetName()),State:"uploaded",Size:int64(len(body)),Digest:"sha256:"+hex.EncodeToString(hash[:])},
  {Name:"SHA256SUMS",URL:publicAssetURL(tag,"SHA256SUMS"),State:"uploaded",Size:int64(len(manifest)),Digest:"sha256:"+hex.EncodeToString(sums[:])},
 }},manifest
}
func TestStableReleaseDiscoveryAndPublicAssetInstallation(t *testing.T){
 const binary="verified fixture executable"
 rel,sums:=updaterReleaseFixture("v9.8.7",binary)
 data,_:=json.Marshal(rel)
 calls:=0
 updaterFixture(t,func(r *http.Request)(*http.Response,error){
  switch r.URL.String(){
  case latestReleaseAPI:
   calls++;return updaterResponse(r,200,string(data)),nil
  case publicAssetURL(rel.Tag,"SHA256SUMS"):
   if r.Header.Get("Authorization")!=""{t.Fatal("token exposed to download")}
   return updaterResponse(r,200,sums),nil
  case publicAssetURL(rel.Tag,assetName()):
   if r.Header.Get("Authorization")!=""{t.Fatal("token exposed to download")}
   response:=updaterResponse(r,302,"")
   response.Header.Set("Location","https://release-assets.githubusercontent.com/fixture")
   return response,nil
  case "https://release-assets.githubusercontent.com/fixture":
   if r.Header.Get("Authorization")!=""{t.Fatal("token exposed to CDN")}
   return updaterResponse(r,200,binary),nil
  default:return nil,fmt.Errorf("unexpected request %s",r.URL)
  }
 })
 t.Setenv("SYNCRIA_GITHUB_TOKEN","test-token")
 got,err:=latestRelease(context.Background());if err!=nil{t.Fatal(err)}
 if got.Tag!=rel.Tag||calls!=1{t.Fatalf("wrong discovery: %+v, calls=%d",got,calls)}
 dir:=t.TempDir();base:=filepath.Join(dir,"runtime")
 if err=os.MkdirAll(base,0700);err!=nil{t.Fatal(err)}
 if err=os.WriteFile(filepath.Join(base,"current"),[]byte("old"),0700);err!=nil{t.Fatal(err)}
 path,err:=updateBinary(context.Background(),dir,got);if err!=nil{t.Fatal(err)}
 current,_:=os.ReadFile(path);previous,_:=os.ReadFile(filepath.Join(base,"previous"))
 if string(current)!=binary||string(previous)!="old"{t.Fatal("promotion or rollback preservation failed")}
}
func TestReleaseFallbackDuringAPIRateLimit(t *testing.T){
 rel,sums:=updaterReleaseFixture("v9.8.7","fixture")
 updaterFixture(t,func(r *http.Request)(*http.Response,error){
  switch r.URL.String(){
  case latestReleaseAPI:
   response:=updaterResponse(r,403,`{"message":"API rate limit exceeded"}`)
   response.Header.Set("X-RateLimit-Remaining","0")
   return response,nil
  case publicLatestURL:
   response:=updaterResponse(r,302,"");response.Header.Set("Location",publicReleaseBase+"tag/"+rel.Tag);return response,nil
  case publicAssetURL(rel.Tag,"SHA256SUMS"):
   return updaterResponse(r,200,sums),nil
  case publicAssetURL(rel.Tag,assetName()):
   response:=updaterResponse(r,200,"fixture")
   return response,nil
  default:return nil,fmt.Errorf("unexpected request %s",r.URL)
  }
 })
 for i:=0;i<2;i++{
  got,err:=latestRelease(context.Background());if err!=nil||got.Tag!=rel.Tag{t.Fatalf("fallback failed: %+v %v",got,err)}
 }
}
func TestReleaseRejectsUnpublishedUnsafeOrAmbiguousAssets(t *testing.T){
 rel,_:=updaterReleaseFixture("v9.8.7","fixture")
 for _,bad:=range []releaseInfo{
  {Tag:rel.Tag,Draft:true,Assets:rel.Assets},
  {Tag:rel.Tag,Prerelease:true,Assets:rel.Assets},
  {Tag:"v9.8.7-beta.1",Assets:rel.Assets},
  {Tag:rel.Tag,Assets:rel.Assets[:1]},
  {Tag:rel.Tag,Assets:append(append([]releaseAsset{},rel.Assets...),rel.Assets[0])},
 }{if validateRelease(bad)==nil{t.Fatalf("accepted bad release %+v",bad)}}
 bad:=rel;bad.Assets=append([]releaseAsset{},rel.Assets...);bad.Assets[0].URL="https://example.org/evil"
 if validateRelease(bad)==nil{t.Fatal("accepted external download")}
 if newerVersion("v9.8.7-beta.1","v0.8.7"){t.Fatal("accepted prerelease version")}
}
func TestPublicAssetRejectsWrongDigestAndUnsafeRedirect(t *testing.T){
 rel,_:=updaterReleaseFixture("v9.8.7","fixture")
 a:=rel.Assets[0]
 updaterFixture(t,func(r *http.Request)(*http.Response,error){return updaterResponse(r,200,"corrupt"),nil})
 if err:=downloadAsset(context.Background(),a,filepath.Join(t.TempDir(),"binary"));err==nil{t.Fatal("wrong digest accepted")}
 updaterTransport=updaterRoundTripFunc(func(r *http.Request)(*http.Response,error){
  if r.URL.Host!="github.com"{t.Fatal("unsafe redirect followed")}
  response:=updaterResponse(r,302,"");response.Header.Set("Location","https://example.org/evil");return response,nil
 })
 if err:=downloadAsset(context.Background(),a,filepath.Join(t.TempDir(),"binary"));err==nil{t.Fatal("unsafe redirect accepted")}
}
func TestDuplicatePlatformChecksumRejected(t *testing.T){
 line:=strings.Repeat("a",64)+"  "+assetName()+"\n"
 if _,err:=expectedChecksum([]byte(line+line),assetName());err==nil{t.Fatal("duplicate manifest entry accepted")}
}
