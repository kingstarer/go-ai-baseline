"""Offline grading of the quiz and a submitted Go regression test."""

import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[4]
ANSWERS = "BDACBDACDBCA"
TEST = "TestEntryHistory"
# Each variant changes one observable rule in the reference implementation.
MUTATIONS = {
    "early": ("Sub(prev) < row.History.Interval", "Sub(prev) < 0"),
    "boundary": ("Sub(prev) < row.History.Interval", "Sub(prev) <= row.History.Interval"),
    "other-device": ("historyKey{Did: row.Did,", "historyKey{Did: 0,"),
    "no-retry": ("return w.appendOnce(rows)", "return err"),
    "failure-advances-clock": ("w.failures++", "w.lastWritten = last\n\t\tw.failures++"),
}


def quiz(answers):
    if not re.fullmatch(r"[ABCD]{12}", answers):
        raise ValueError("请提供完整的 12 个大写选项字母")
    wrong = [i for i, (a, b) in enumerate(zip(answers, ANSWERS), 1) if a != b]
    print(f"基础题 {12 - len(wrong)}/12，错题 {wrong}")
    return int(len(wrong) > 1)


def run_case(folder, submission, source):
    package = ROOT / "backend/internal/iot"
    candidate = package / "entry_exam_test.go"
    if candidate.exists():
        raise ValueError("请在独立的干净考官副本中运行，交卷文件放在副本外")
    variant = folder / "history.go"
    variant.write_text(source, encoding="utf-8")
    overlay = folder / "overlay.json"
    files = {str(candidate): str(submission), str(package / "history.go"): str(variant)}
    overlay.write_text(json.dumps({"Replace": files}), encoding="utf-8")
    env = dict(os.environ, GOWORK="off", GOPROXY="off", GOTOOLCHAIN="local", GOFLAGS="")
    for key in ("TEST_DATABASE_URL", "TEST_TIMESERIES_URL", "APP_DATABASE_URL", "APP_TIMESERIES_URL"):
        env.pop(key, None)
    result = subprocess.run(
        ["go", "test", "-json", "-count=1", "-timeout=15s", "-overlay", str(overlay),
         "-run", f"^{TEST}$", "./internal/iot"],
        cwd=ROOT / "backend", env=env, capture_output=True, timeout=90, encoding="utf-8", errors="replace",
    )
    events = [json.loads(line) for line in result.stdout.splitlines() if line.startswith("{")]
    actions = [e["Action"] for e in events if e.get("Test") == TEST]
    if any(e["Action"] == "skip" for e in events):
        raise ValueError("出现跳过的测试，请检查提交")
    log = "".join(e.get("Output", "") for e in events) + result.stderr
    if actions.count("run") != 1 or "panic:" in log or "fatal error:" in log:
        raise ValueError("测试缺失、编译失败或异常退出\n" + log[-1200:])
    if result.returncode == 0 and actions[-1] == "pass":
        return True
    if result.returncode == 1 and actions[-1] == "fail":
        print(log[-650:])
        return False
    raise ValueError("未得到有效测试结果\n" + log[-1200:])


def practical(submission):
    submission = submission.resolve(strict=True)
    if submission.name != "entry_exam_test.go" or not submission.is_file():
        raise ValueError("交卷文件名应为 entry_exam_test.go")
    source = (ROOT / "backend/internal/iot/history.go").read_text(encoding="utf-8")
    with tempfile.TemporaryDirectory() as tmp:
        folder = Path(tmp)
        if not run_case(folder, submission, source):
            print("原始版本未通过，停止判分")
            return 1
        print("原始版本通过")
        missed = []
        for name, (old, new) in MUTATIONS.items():
            expected = 2 if name == "other-device" else 1
            if source.count(old) != expected:
                raise ValueError(f"{name} 基线已变化，请重新校准题目")
            if run_case(folder, submission, source.replace(old, new)):
                missed.append(name)
                print(name, "漏检")
            else:
                print(name, "已检出")
    print(f"实作检出 {len(MUTATIONS) - len(missed)}/{len(MUTATIONS)}，漏检 {missed}")
    return int(bool(missed))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("quiz").add_argument("answers")
    commands.add_parser("practical").add_argument("submission", type=Path)
    args = parser.parse_args()
    try:
        if args.command == "quiz":
            return quiz(args.answers)
        return practical(args.submission)
    except (ValueError, OSError, subprocess.TimeoutExpired) as error:
        print(error, file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
