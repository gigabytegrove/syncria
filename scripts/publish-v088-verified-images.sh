#!/usr/bin/env bash
# Publish exact existing Syncria 0.8.8 images, not a new release or build.
set -Eeuo pipefail
umask 077
export LC_ALL=C GH_PROMPT_DISABLED=1
WORK="$(realpath -m "${1:?work directory}")"
mkdir -p "$WORK"
cd "$WORK"
exec 9>"$WORK/.lock"
flock -n 9
REPO=gigabytegrove/syncria
IMAGE=ghcr.io/$REPO
TAG=v0.8.8
PIN=bc14871a038432bcc5e2d1845eee273a8860a27e
test "$(gh api "repos/$REPO/releases/latest" --jq .tag_name)" = "$TAG"
test "$(gh api "repos/$REPO/commits/$TAG" --jq .sha)" = "$PIN"
for arch in amd64 arm64; do
  asset="syncria-$TAG-docker-linux-$arch.tar.gz"
  if [[ ! -f "$asset" ]]; then
    curl -fsSL --retry 3 --connect-timeout 20 --max-time 900 "https://github.com/$REPO/releases/download/$TAG/$asset" -o "$asset.tmp"
    mv "$asset.tmp" "$asset"
  fi
done
printf '%s  %s\n' \
  10a8fcc6490d7bd034b43aa41884a0d7a0ea570044c5e3c4d6c3091473fc78c5 syncria-v0.8.8-docker-linux-amd64.tar.gz \
  f6721f9f5f0d4ac43aa0ba90747d2e9935ffb8d62e95daf92adc8b1e4ca83335 syncria-v0.8.8-docker-linux-arm64.tar.gz | sha256sum -c -
# Use the authenticated human account; repository GITHUB_TOKEN lacks package write access.
gh auth token --hostname github.com | docker login ghcr.io --username "$(gh api user --jq .login)" --password-stdin
python3 - "$WORK" <<'PY'
import hashlib,json,pathlib,subprocess,tarfile,urllib.parse,urllib.request,urllib.error,sys
work=pathlib.Path(sys.argv[1])
repo="gigabytegrove/syncria"; image="ghcr.io/"+repo; tag="v0.8.8"
arches=("amd64","arm64")
def run(*args): subprocess.run(args,check=True)
def out(*args): return subprocess.check_output(args,text=True).strip()
expected={}; ids={}
for arch in arches:
    path=work/f"syncria-{tag}-docker-linux-{arch}.tar.gz"
    with tarfile.open(path,"r:gz") as t:
        rows=json.load(t.extractfile("manifest.json"))
        assert len(rows)==1 and rows[0]["RepoTags"]==[f"{image}:{tag}"]
        raw=t.extractfile(rows[0]["Config"]).read(); config=json.loads(raw)
        assert config["os"]=="linux" and config["architecture"]==arch
        expected[arch]="sha256:"+hashlib.sha256(raw).hexdigest()
        ids[arch]={expected[arch]}
        try: index=json.load(t.extractfile("index.json"))
        except KeyError: index={"manifests":[]}
        for desc in index["manifests"]:
            digest=desc["digest"]
            raw=t.extractfile("blobs/sha256/"+digest.split(":",1)[1]).read()
            assert "sha256:"+hashlib.sha256(raw).hexdigest()==digest
            if json.loads(raw).get("config",{}).get("digest")==expected[arch]:
                ids[arch].add(digest)
def manifest(ref,missing=False):
    query=urllib.parse.urlencode({"service":"ghcr.io","scope":f"repository:{repo}:pull"})
    with urllib.request.urlopen("https://ghcr.io/token?"+query,timeout=60) as r: token=json.load(r)["token"]
    req=urllib.request.Request(f"https://ghcr.io/v2/{repo}/manifests/{ref}",headers={
        "Authorization":"Bearer "+token,
        "Accept":"application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"})
    try:
        with urllib.request.urlopen(req,timeout=60) as r: return json.load(r)
    except urllib.error.HTTPError as e:
        if missing and e.code==404: return None
        raise
def check_index(ref,missing=False):
    obj=manifest(ref,missing)
    if obj is None:return False
    result={}
    for d in obj["manifests"]:
        p=d["platform"]
        assert p["os"]=="linux" and p["architecture"] in arches and p["architecture"] not in result
        result[p["architecture"]]=manifest(d["digest"])["config"]["digest"]
    if result!=expected: raise RuntimeError("Existing index differs: "+ref)
    print("PASS: anonymous index",ref,flush=True)
    return True
for ref in (tag,tag[1:]):check_index(ref,True)
for arch in arches:
    ref=f"{tag}-{arch}"
    obj=manifest(ref,True)
    if obj is not None:
        assert obj["config"]["digest"]==expected[arch],"existing architecture differs"
        print("Reusing",ref,flush=True);continue
    run("docker","load","-i",str(work/f"syncria-{tag}-docker-linux-{arch}.tar.gz"))
    local=json.loads(out("docker","image","inspect","--platform",f"linux/{arch}",f"{image}:{tag}"))[0]
    assert local["Architecture"]==arch and local["Id"] in ids[arch]
    run("docker","tag",local["Id"],f"{image}:{ref}")
    run("docker","push","--platform",f"linux/{arch}",f"{image}:{ref}")
    assert manifest(ref)["config"]["digest"]==expected[arch]
for ref in (tag,tag[1:]):
    if not check_index(ref,True):
        run("docker","buildx","imagetools","create","--tag",f"{image}:{ref}",*[f"{image}:{tag}-{arch}" for arch in arches])
    assert check_index(ref)
assert out("gh","api",f"repos/{repo}/releases/latest","--jq",".tag_name")==tag
run("docker","buildx","imagetools","create","--tag",f"{image}:latest",f"{image}:{tag}")
for ref in (tag,tag[1:],"latest"): assert check_index(ref)
(work/"PUBLICATION-PASS").write_text("Syncria v0.8.8 published; exact AMD64/ARM64 configs verified anonymously.\n")
PY
echo "PASS: Syncria v0.8.8 distribution; no compilation or deployment changes"
