package main

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "os"
 "path/filepath"
 "testing"
 "time"
)

// The opt-in network gate uses actual public GitHub release metadata and
// assets, without deploying an application or contacting a user's NAS.
func TestPublishedStableReleaseDownloadAndStage(t *testing.T) {
 if os.Getenv("SYNCRIA_LIVE_UPDATE_TEST")!="1" {t.Skip("live release gate is opt-in")}
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Minute)
 defer cancel()
 r,err:=latestRelease(ctx);if err!=nil{t.Fatal(err)}
 if r.Tag!="v0.8.8"{t.Fatalf("unexpected stable release %s",r.Tag)}
 dir:=t.TempDir();base:=filepath.Join(dir,"runtime")
 if err=os.MkdirAll(base,0700);err!=nil{t.Fatal(err)}
 if err=os.WriteFile(filepath.Join(base,"current"),[]byte("previous runtime fixture"),0700);err!=nil{t.Fatal(err)}
 path,err:=updateBinary(ctx,dir,r);if err!=nil{t.Fatal(err)}
 bytes,err:=os.ReadFile(path);if err!=nil{t.Fatal(err)}
 sum:=sha256.Sum256(bytes)
 if got:=hex.EncodeToString(sum[:]);got!="f93f9097e9b6a51e026310227d06ee8e8babc8838c1213e86a7dd1c4238e442b"{t.Fatalf("release binary checksum: %s",got)}
 previous,err:=os.ReadFile(filepath.Join(base,"previous"))
 if err!=nil||string(previous)!="previous runtime fixture"{t.Fatalf("rollback preservation failed: %v",err)}
}
