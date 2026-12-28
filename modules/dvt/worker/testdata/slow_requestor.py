# SPDX-License-Identifier: Apache-2.0
"""Runs the worker with a requesting thread that is slow to notice that the
connection is up. The target's answer is then always read first, which without
this happens only now and then on a busy machine (rejection_engines_test.go)."""
import importlib.util
import pathlib
import threading
import time

from pynetdicom import transport

spec = importlib.util.spec_from_file_location(
    "libredvt_worker", pathlib.Path(__file__).resolve().parents[1] / "libredvt_worker.py")
worker = importlib.util.module_from_spec(spec)
spec.loader.exec_module(worker)


class SlowEvent(threading.Event):
    def wait(self, timeout=None):
        done = super().wait(timeout)
        time.sleep(0.5)
        return done


original = transport.AssociationSocket.__init__


def slow_init(self, *args, **kwargs):
    original(self, *args, **kwargs)
    if not self._ready.is_set():
        self._ready = SlowEvent()


transport.AssociationSocket.__init__ = slow_init
worker.main()
