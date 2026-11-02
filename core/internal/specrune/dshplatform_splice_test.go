package specrune

import "testing"

func TestSpliceDshBlockBranches(t *testing.T) {
	block := DshManagedBlock()
	const start = "# --- specrune managed（删除下面这条 insert 即可卸载）---"
	const end = "# --- end specrune managed ---"

	cases := []struct{ name, cur, wantAction string }{
		{"无块追加", "# header\n- id: x\n", "updated"},
		{"空文件", "", "updated"},
		{"有块替换", start + "\nOLD\n" + end + "\n", "updated"},
		{"块相同", block, "unchanged"},
		{"块被改过缩进", start + "\n   - insert:\n      - id: specrune\n" + end + "\n", "updated"},
		{"块在中间", "- id: a\n" + block + "\n- id: b\n", "unchanged"},
		{"只有首标记", start + "\n- id: x\n", "err"},
		{"只有尾标记", "- id: x\n" + end + "\n", "err"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, action, err := spliceDshBlock(c.cur, block)
			if c.wantAction == "err" {
				if err == nil {
					t.Fatal("应报错")
				}
				return
			}
			if err != nil {
				t.Fatalf("意外错误: %v", err)
			}
			if action != c.wantAction {
				t.Fatalf("action = %s，want %s", action, c.wantAction)
			}
		})
	}
}
