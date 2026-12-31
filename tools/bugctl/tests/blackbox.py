"""Exercise a built bugctl executable using local synthetic fixtures."""

import concurrent.futures
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import sys
import tempfile


def main(exe, root):
    db = root / '合成 # source.db'
    env = dict(os.environ, BUGCTL_DB=str(db))

    def invoke(*args, data=None, cwd=root, error=None, binary=exe, command_env=env):
        if isinstance(data, dict):
            data = json.dumps(data, ensure_ascii=False).encode('utf-8')
        proc = subprocess.run([binary, *args], input=data or b'', capture_output=True,
                              cwd=cwd, env=command_env, timeout=30)
        if error:
            assert proc.returncode != 0 and not proc.stdout, (args, proc)
            got = json.loads(proc.stderr)['error']['code']
            assert got == error, (args, error, proc)
            return
        assert proc.returncode == 0 and not proc.stderr, (args, proc)
        return json.loads(proc.stdout.decode('utf-8'))

    def git(*args):
        subprocess.run(['git', *args], cwd=root, check=True, capture_output=True, timeout=20)

    assert 'help' in invoke('--help')
    assert 'transaction' in invoke('schema', '--field', 'type')['values']
    assert not db.exists()
    default_dir = root / '复制发行版'
    default_dir.mkdir()
    default_binary = shutil.copy2(exe, default_dir / Path(exe).name)
    default_env = {k: v for k, v in env.items() if k != 'BUGCTL_DB'}
    assert invoke('project', 'list', binary=default_binary, command_env=default_env) == []
    assert (default_dir / 'data' / 'bugs.db').is_file()
    assert not db.exists()

    with concurrent.futures.ThreadPoolExecutor(max_workers=20) as pool:
        assert list(pool.map(lambda _: invoke('project', 'list'), range(24))) == [[]] * 24

    repo, worktree = root / 'git主工作区', root / 'git附加工作区'
    git('init', '-q', str(repo))
    git('-C', str(repo), '-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid',
        '-c', 'commit.gpgsign=false', 'commit', '--allow-empty', '-m', 'synthetic fixture')
    git('-C', str(repo), 'worktree', 'add', '--detach', str(worktree), 'HEAD')
    nested = worktree / '子目录'
    nested.mkdir()
    assert invoke('project', 'add', '--code', 'DEMO', '--name', 'Demo', '--path', str(repo))['code'] == 'DEMO'
    assert invoke('project', 'add', '--code', 'APP', '--name', 'SampleApp')['code'] == 'APP'
    assert [p['code'] for p in invoke('project', 'list')] == ['APP', 'DEMO']
    fixture = {
        'title': '合成故障 <线程上下文>', 'module': '设备采集', 'type': 'concurrency',
        'detected_stage': 'integration_test', 'detected_by': '合成测试', 'detected_environment': '独立临时库',
        'detected_version': 'fixture-v1', 'detected_commit': 'synthetic', 'detected_at': '2026-12-29T00:00:00Z',
        'expected': '线程独立', 'actual': '继承了上一请求', 'root_cause': 'implementation',
        'root_cause_detail': '线程工厂继承', 'escape_reason': 'missing_test', 'escape_detail': '缺少线程创建测试',
        'prevention_type': 'automated_test', 'prevention_action': '补齐回归覆盖',
    }
    fixture_file = root / '合成输入.json'
    fixture_file.write_text(json.dumps(fixture, ensure_ascii=False), encoding='utf-8-sig')
    b = invoke('create', '--input', str(fixture_file), '--request-key', 'issue-a', cwd=nested)
    assert b['id'] == 'DEMO-0001' and b['title'] == fixture['title']
    assert invoke('create', '--project', 'APP', '--input', '-', data={'title': '隔离 DEMO'})['id'] == 'APP-0001'
    assert invoke('list', '--status', 'open', '--module', '设备采集', '--limit', '20', '--fields', 'id,title,status', cwd=repo) == [
        {'id': 'DEMO-0001', 'title': fixture['title'], 'status': 'open'}]
    assert invoke('search', '--project', 'DEMO', '--keyword', '上一请求', '--fields', 'id,description') == [
        {'id': 'DEMO-0001', 'description': None}]
    assert invoke('list', '--project', 'APP', '--type', 'unknown', '--fields', 'id') == [{'id': 'APP-0001'}]
    invoke('list', error='PROJECT_REQUIRED')
    invoke('list', '--project', 'DEMO', '--all-projects', error='USAGE')
    invoke('show', 'DEMO-0001', '--project', 'APP', error='PROJECT_MISMATCH')
    invoke('update', 'DEMO-0001', '--project', 'APP', '--version', '1', error='PROJECT_MISMATCH')
    invoke('show', 'DEMO-9999', error='NOT_FOUND')
    invoke('create', '--project', 'APP', data=b'{"title":"x"} []', error='INVALID_INPUT')
    invoke('create', '--project', 'APP', data={'title': '合成', 'type': 'invalid'}, error='INVALID_INPUT')
    invoke('close', 'DEMO-0001', '--version', '1', error='INVALID_TRANSITION')
    invoke('start', 'DEMO-0001', '--version', '1', '--actor', '修复 Agent')
    invoke('resolve', 'DEMO-0001', '--version', '2', '--input', '-', data={'fixed_by': '修复 Agent', 'fix_commit': 'synthetic-a'})
    invoke('reopen', 'DEMO-0001', '--version', '3', '--note', '首次复验失败')
    invoke('resolve', 'DEMO-0001', '--version', '4', '--input', '-', data={'fix_commit': 'synthetic-b', 'regression_case': '触发两次线程初始化'})
    invoke('close', 'DEMO-0001', '--version', '5', '--input', '-', data={'verified_by': '验证 Agent', 'verification_detail': '复验通过'})
    invoke('update', 'DEMO-0001', '--version', '5', data={'title': '旧版本覆盖'}, error='VERSION_CONFLICT')
    duplicate_id = invoke('create', '--project', 'DEMO', data={'title': '合成重复'})['id']
    invoke('duplicate', duplicate_id, '--target', 'DEMO-0001', '--version', '1')
    replay = invoke('duplicate', duplicate_id, '--target', 'DEMO-0001', '--version', '2')
    assert replay['replayed'] and replay['version'] == 2
    rejected_id = invoke('create', '--project', 'DEMO', data={'title': '合成无效'})['id']
    invoke('reject', rejected_id, '--version', '1', '--note', '合成误报')
    invoke('link', 'APP-0001', '--relation', 'same_origin', '--target', 'DEMO-0001', '--version', '1')
    assert invoke('link', 'DEMO-0001', '--relation', 'same_origin', '--target', 'APP-0001', '--version', '6')['replayed']
    invoke('link', 'APP-0001', '--relation', 'recurrence', '--target', 'DEMO-0001', '--version', '2')
    before = invoke('show', 'DEMO-0001')
    assert before['status'] == 'closed' and before['verified_by'] == '验证 Agent' and len(before['relations']) == 3
    history = invoke('history', 'DEMO-0001')
    assert [e['action'] for e in history] == ['create', 'start', 'resolve', 'reopen', 'resolve', 'close']
    assert history[2]['changes']['fix_commit'] == 'synthetic-a' and history[4]['changes']['fix_commit'] == 'synthetic-b'
    assert invoke('stats', '--project', 'DEMO', '--group-by', 'root_cause')['groups'] == [{'value': 'implementation', 'count': 1}]
    assert invoke('stats', '--all-projects', '--days', '30', '--group-by', 'project')['total'] == 2
    assert len(invoke('list', '--all-projects', '--limit', '2', '--offset', '2')) == 2

    # Distinct paths inside a registered worktree can identify two projects.
    invoke('project', 'add', '--code', 'ALT', '--name', '合成歧义', '--path', str(nested))
    invoke('list', cwd=nested, error='AMBIGUOUS_PROJECT')
    assert len(invoke('list', '--project', 'DEMO', cwd=nested)) == 3

    def parallel_create(i):
        key = 'shared' if i < 8 else f'worker-{i}'
        return invoke('create', '--project', 'DEMO', '--request-key', key, data={'title': '合成并发' + key})

    with concurrent.futures.ThreadPoolExecutor(max_workers=16) as pool:
        results = list(pool.map(parallel_create, range(24)))
    assert len({r['id'] for r in results}) == 17
    assert sum(r.get('replayed', False) for r in results) == 7
    assert {int(r['id'].split('-')[1]) for r in results} == set(range(4, 21))
    invoke('create', '--project', 'DEMO', '--request-key', 'shared', data={'title': '换内容'}, error='IDEMPOTENCY_CONFLICT')
    assert invoke('create', '--project', 'DEMO', '--request-key', 'issue-a', data=fixture)['id'] == 'DEMO-0001'

    # Hold a reader before commit to pin the WAL and a writer with uncommitted data.
    online, restored = root / 'online.db', root / 'restored.db'
    reader = sqlite3.connect(db, timeout=10)
    writer = sqlite3.connect(db, timeout=10)
    try:
        assert reader.execute('PRAGMA journal_mode').fetchone()[0] == 'wal'
        reader.execute('BEGIN')
        reader.execute('SELECT count(*) FROM bugs').fetchone()
        live = invoke('create', '--project', 'APP', data={'title': '已提交 WAL'})
        writer.execute('BEGIN IMMEDIATE')
        writer.execute("UPDATE projects SET name='未提交 WAL' WHERE code='APP'")
        assert (db.parent / f'{db.name}-wal').stat().st_size > 0
        invoke('backup', '--all-projects', '--out', str(online))
        invoke('restore', '--input', str(online), '--db', str(restored))
        assert invoke('show', live['id'], '--db', str(restored))['title'] == '已提交 WAL'
        assert [p['name'] for p in invoke('project', 'list', '--db', str(restored)) if p['code'] == 'APP'] == ['SampleApp']
        assert invoke('show', 'DEMO-0001', '--db', str(restored)) == before
        invoke('restore', '--input', str(online), '--db', str(restored), error='ALREADY_EXISTS')
    finally:
        writer.close()
        reader.close()

    archive = root / 'export.json'
    meta = invoke('export', '--all-projects', '--out', str(archive))
    assert {k: meta[k] for k in ('projects', 'bugs', 'events', 'relations')} == {
        'projects': 3, 'bugs': 22, 'events': 31, 'relations': 3}
    imported = root / 'imported.db'
    invoke('import', '--input', '-', '--db', str(imported), data=archive.read_bytes())
    assert invoke('show', 'DEMO-0001', '--db', str(imported)) == before
    assert invoke('stats', '--all-projects', '--db', str(imported))['total'] == 20
    invoke('import', '--input', str(archive), '--db', str(imported), error='ALREADY_EXISTS')
    invoke('export', '--all-projects', '--out', str(archive), error='ALREADY_EXISTS')
    assert invoke('create', '--project', 'APP', '--db', str(imported), data={'title': '导入后接续'})['id'] == 'APP-0003'
    print('PASS bugctl: default/explicit/env DB, Git + worktree scope and ambiguity, Chinese JSON file/stdin,')
    print('lifecycle/CAS, 24 concurrent processes -> 17 records + 7 replays, effective statistics,')
    print('versioned import/export: 3 projects / 22 bugs / 31 events / 3 links, live WAL backup and restore.')


if __name__ == '__main__':
    with tempfile.TemporaryDirectory(prefix='bugctl-blackbox-') as temp:
        main(str(Path(sys.argv[1]).resolve(strict=True)), Path(temp))
