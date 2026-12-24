package cloud

import (
	"os/exec"
	"strings"
	"testing"
)

func TestBuildTaskListExpressionUsesInfoHashFilter(t *testing.T) {
	t.Parallel()

	expr := buildTaskListExpression(0, 1, "ABC123def")
	if !strings.Contains(expr, `body.set('info_hash', "abc123def")`) {
		t.Fatalf("missing info_hash filter: %s", expr)
	}
	if strings.Contains(expr, "body.set('stat'") {
		t.Fatal("hash filter must not also send stat paging")
	}

	paged := buildTaskListExpression(12, 3, "")
	if !strings.Contains(paged, `body.set('stat', "12")`) || !strings.Contains(paged, `body.set('page', "3")`) {
		t.Fatalf("paged expression lost stat/page: %s", paged)
	}
	if strings.Contains(paged, "body.set('info_hash'") {
		t.Fatal("paged expression must not send info_hash")
	}
}

func TestDeleteTaskExpressionUsesInfoHash(t *testing.T) {
	t.Parallel()

	expr := buildDeleteTaskExpression("ABC123")
	if !strings.Contains(expr, "ac=task_del") {
		t.Fatalf("missing task_del endpoint: %s", expr)
	}
	if !strings.Contains(expr, `body.append('hash[0]', "abc123")`) {
		t.Fatalf("missing hash[0] parameter: %s", expr)
	}
}

func TestTaskListDistinguishesLookupFailureFromEmpty(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("需要 Node.js 执行浏览器脚本")
	}
	expr := buildTaskListExpression(0, 1, "abc")
	script := `
async function lookup(ok, body) {
	const fetch = async () => ({ ok, json: async () => body });
	return ` + expr + `;
}
(async () => {
	for (const args of [[false, {tasks: []}], [true, {state: false, tasks: []}], [true, {}]]) {
		await require('node:assert').rejects(lookup(...args));
	}
	require('node:assert').deepStrictEqual(await lookup(true, {state:true,tasks:[]}), []);
	const [bad, good] = await lookup(true, {state:true,tasks:[
		{file_id:"11",delete_file_id:9007199254740993},
		{file_id:"11",delete_file_id:"9007199254740993"}
	]});
	require('node:assert').deepStrictEqual([bad.file_id,bad.delete_file_id,good.delete_file_id],["","","9007199254740993"]);
})().catch(e=>{console.error(e);process.exitCode=1});
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
}
