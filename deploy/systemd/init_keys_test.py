import base64
from pathlib import Path
import stat
import tempfile
import unittest

from init_keys import create_keys


class KeyTests(unittest.TestCase):
    def test_refuse_unsafe_directory_and_dangling_key(self):
        with tempfile.TemporaryDirectory() as temp:
            directory = Path(temp).resolve()
            directory.chmod(0o755)
            with self.assertRaises(SystemExit):
                create_keys(directory)
            directory.chmod(0o700)
            link = directory / 'share.key'
            link.symlink_to('missing')
            with self.assertRaises(SystemExit):
                create_keys(directory)
            self.assertEqual(list(directory.iterdir()), [link])

    def test_create_once(self):
        with tempfile.TemporaryDirectory() as temp:
            directory = Path(temp).resolve()
            create_keys(directory)
            keys = {p.name: p.read_bytes() for p in directory.iterdir()}
            self.assertEqual(set(keys), {'session.key', 'token.key', 'audit.key', 'csrf.key', 'share.key'})
            self.assertEqual(len(set(keys.values())), 5)
            for name, value in keys.items():
                self.assertEqual(stat.S_IMODE((directory / name).stat().st_mode), 0o400)
                self.assertEqual(len(value), 43)
                self.assertEqual(len(base64.urlsafe_b64decode(value + b'=')), 32)
            (directory / 'session.key').unlink()
            with self.assertRaises(SystemExit):
                create_keys(directory)
            self.assertFalse((directory / 'session.key').exists())
            self.assertEqual((directory / 'share.key').read_bytes(), keys['share.key'])


if __name__ == '__main__':
    unittest.main()
