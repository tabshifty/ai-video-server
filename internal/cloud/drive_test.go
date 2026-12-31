package cloud

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestMediaExpressionLimits(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("需要 Node.js 执行浏览器脚本")
	}
	script := `
const assert = require('node:assert/strict')
async function check(length, chunks, expected, playlist=false, encoding=null) {
 let cancelled=false, reads=0
 const reader={
   async cancel(){cancelled=true;throw new Error('传输已关闭')},
   async read(){
     const n=chunks[reads++]
     return n ? {value:new Uint8Array(n).fill(0x47)} : {done:true}
   }
 }
 const fetch=async()=>({ok:true,headers:{get:k=>k==='content-length'?length:encoding},body:{getReader:()=>reader}})
 const result=await (playlist ? ` + mediaExpression("https://115.com/list", maxPlaylistBytes, false) + ` : ` + mediaExpression("https://115.com/part", maxSegmentBytes, false) + `)
 if (expected) {
   assert.deepEqual(result,expected)
   assert.equal(cancelled,true)
   assert.equal(reads,expected.atLeast?chunks.length:0)
 } else {
   const bytes=Buffer.from(result.data,'base64')
   assert.equal(bytes.length,length)
   assert.equal(bytes[0],0x47)
   assert.equal(bytes.at(-1),0x47)
   assert.equal(cancelled,false)
 }
}
(async()=>{
 for(const n of [17327772,16843860]) await check(n,[16384,n-16384])
 await check(33554433,[],{oversize:33554433})
 await check(40000000,[],{oversize:40000000},false,'identity')
 await check(40000000,[33554433],{oversize:33554433,atLeast:true},false,'gzip')
 await check(null,[33554433],{oversize:33554433,atLeast:true})
 await check(188,[188,33554432],{oversize:33554620,atLeast:true})
 await check(2097153,[],{oversize:2097153},true)
})().catch(e=>{console.error(e);process.exitCode=1})`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("分片读取异常 %v: %s", err, out)
	}
}

func TestDrivePlaylist(t *testing.T) {
	base := "https://115.com/a/stream.m3u8"
	p, err := parseMedia(base, "#EXTM3U\n#EXT-X-TARGETDURATION:10\n#EXTINF:10,\nclip.ts?secret=1\n#EXT-X-ENDLIST")
	if err != nil || len(p.Parts) != 1 || strings.Contains(p.Text, "secret") || !strings.Contains(p.Text, "0.ts") {
		t.Fatal(p, err)
	}
	for _, raw := range []string{"https://115.com.bad.org/x", "http://115.com/x", "https://evil.org/", "//127.0.0.1/x", "https://evil.com@115.com/x"} {
		if _, err := parseMedia(base, "#EXTM3U\n#EXTINF:10,\n"+raw); err == nil {
			t.Fatal(raw)
		}
	}
	if _, err := parseMedia(base, "#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"a\"\na.ts"); err == nil {
		t.Fatal("key escaped")
	}
}

func TestDriveSelectionScope(t *testing.T) {
	d := NewDrive(nil)
	owner := uuid.New()
	d.files["valid"] = selection{owner: owner, until: time.Now().Add(time.Minute)}
	d.files["expired"] = selection{owner: owner, until: time.Now().Add(-time.Minute)}
	if _, ok := d.Selected(owner, "valid"); !ok {
		t.Fatal("选择失效")
	}
	if _, ok := d.Selected(uuid.New(), "valid"); ok {
		t.Fatal("跨管理员复用")
	}
	if _, ok := d.Selected(owner, "expired"); ok {
		t.Fatal("复用过期选择")
	}
}

func TestDriveAttachmentSelection(t *testing.T) {
	d := NewDrive(nil)
	owner := uuid.New()
	f := DriveFile{ID: "7", Account: "1", Pick: "p", Parent: "0", Name: "字幕.srt", Other: true}
	d.files["attachment"] = selection{file: f, owner: owner, until: time.Now().Add(time.Minute)}
	if _, ok := d.Selected(owner, "attachment"); ok || f.Valid() {
		t.Fatal("附件可以被选为视频")
	}
	if _, ok := d.RecycleSelection(owner, "attachment"); !ok {
		t.Fatal("未关联附件不能回收")
	}
	if _, ok := d.RecycleSelection(uuid.New(), "attachment"); ok {
		t.Fatal("跨管理员回收")
	}
	f.Folder = true
	if f.Recyclable() {
		t.Fatal("目录可回收")
	}
	f.Folder = false
	for _, f.Parent = range []string{"", "7", "invalid"} {
		if f.Recyclable() {
			t.Fatal("无效父目录可回收")
		}
	}
}

func TestDriveFileFingerprint(t *testing.T) {
	f := DriveFile{SHA: strings.Repeat("a", 40)}
	if f.verifySHA(strings.Repeat("b", 40)) == nil {
		t.Fatal("接受了与所选文件不一致的内容指纹")
	}
	if f.verifySHA(strings.Repeat("A", 40)) != nil || f.verifySHA("") != nil {
		t.Fatal("应兼容大小写、上游未提供指纹")
	}
	f.SHA = ""
	if f.verifySHA(strings.Repeat("c", 40)) != nil || len(f.SHA) != 40 {
		t.Fatal("应补齐文件指纹")
	}
}

func TestTVSkipDeniedPlaylistBody(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("需要 Node.js")
	}
	script := `
 const assert=require("node:assert/strict")
 const fetch=async()=>new Response('请完成安全验证'+'x'.repeat(30000),{status:403})
 ;(async()=>{
 const result=await ` + mediaExpression("https://115.com/test", maxPlaylistBytes, true) + `
 assert.equal(result.status,403)
 assert.equal(Buffer.from(result.data,"base64").length,8192)
 assert.ok(Buffer.from(result.data,"base64").toString().startsWith("请完成安全验证"))
 const ordinary=await ` + mediaExpression("https://115.com/test", maxPlaylistBytes, false) + `
 assert.deepEqual(ordinary,{status:403})
 })().catch(e=>{console.error(e);process.exitCode=1})`
	if out, e := exec.Command(node, "-e", script).CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
}
