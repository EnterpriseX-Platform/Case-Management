#!/usr/bin/env python3
"""Writes the modules pdpa, iam and sign:

    python3 backend/internal/starters/build/build1.py [key ...]

What comes out is an ordinary solution pack: a zip of the folder can be
imported at Admin > Import. The server reads the folders, never this."""
import importlib, sys
from kit1 import flows

modules = [importlib.import_module(key + "1").m for key in sys.argv[1:] or ["pdpa", "iam", "sign"]]
got = flows(modules)
for m in modules:
    m.write(got)
