"""Run on Linux: python3 -I deploy/systemd/snapshot_test.py."""
import importlib.util
import json
from pathlib import Path
import sys
import tempfile

spec = importlib.util.spec_from_file_location('native_snapshot', Path(__file__).with_name('snapshot.py'))
snapshot = importlib.util.module_from_spec(spec)
spec.loader.exec_module(snapshot)
account = snapshot.pwd.getpwnam('nobody')
env = f'GFP_INSTANCE=example\nGFP_UID={account.pw_uid}\nGFP_GID={account.pw_gid}\nAPP_IMAGE=example/app@sha256:' + 'f'*64 + '\n'
snapshot.compose_identity(env, 'example', account)
for invalid in (env.replace('INSTANCE=example', 'INSTANCE=other'), env.replace('GFP_UID=', 'GFP_UID=0'),
                env + 'APP_IMAGE=example/app:latest\n', env.replace('GFP_GID=', '#GFP_GID=')):
    try:
        snapshot.compose_identity(invalid, 'example', account)
    except ValueError:
        continue
    raise AssertionError('inconsistent Compose deployment accepted')
print('COMPOSE_SNAPSHOT_IDENTITY_PASS')
with tempfile.TemporaryDirectory() as directory:
    marker = Path(directory) / 'pending'
    # A leftover from an interrupted older writer must not prevent retry or
    # cause the writer to follow a planted symlink.
    victim = Path(directory) / 'victim'
    victim.write_text('unchanged')
    marker.with_name('pending.new').symlink_to(victim)
    snapshot.durable_json(marker, {'phase': 'copying'})
    snapshot.durable_json(marker, {'phase': 'ready'})
    assert json.loads(marker.read_text()) == {'phase': 'ready'}
    assert victim.read_text() == 'unchanged'
    assert len(list(Path(directory).glob('pending.*'))) == 1
    dump = Path(directory) / 'mysql.sql'
    with dump.open('xb') as outgoing:
        snapshot.run(sys.executable, '-I', '-c', 'import sys; sys.stdout.buffer.write(b"sql-data")', stdout=outgoing)
    with dump.open('rb') as incoming:
        assert snapshot.run(sys.executable, '-I', '-c', 'import sys; sys.stdout.buffer.write(sys.stdin.buffer.read())', stdin=incoming) == b'sql-data'
print('NATIVE_SNAPSHOT_ATOMIC_MARKER_CHECK_PASS')
