#!/usr/bin/env python3
"""Runs a command in a terminal and answers its questions, for the VM checks.

  answer.py <seconds> <command> [args...]

Standard input holds one question per line, as the text of the prompt, a tab and the answer, in the order they are
asked. The answer @last-group is the last group of the key that the command showed on a line of its own. It prints what
the terminal shows, which holds what the command shows, and ends with the exit code of the command, or 124 after the
time.
"""
import fcntl
import os
import pty
import re
import select
import signal
import struct
import sys
import termios
import time


def answer_of(text, seen):
    if text != "@last-group":
        return text.encode()
    keys = re.findall(rb"^ {4}([A-Za-z0-9-]+-[A-Za-z0-9]+)\r?$", seen, re.M)
    return keys[-1].rsplit(b"-", 1)[-1] if keys else b""


def main():
    questions = [line.rstrip("\n").split("\t", 1) for line in sys.stdin if line.strip()]
    deadline = time.monotonic() + float(sys.argv[1])
    pid, terminal = pty.fork()
    if pid == 0:
        os.execvp(sys.argv[2], sys.argv[2:])
    fcntl.ioctl(terminal, termios.TIOCSWINSZ, struct.pack("HHHH", 50, 200, 0, 0))
    seen, start = b"", 0
    while True:
        if time.monotonic() > deadline:
            os.kill(pid, signal.SIGKILL)
            os.waitpid(pid, 0)
            print("\nanswer.py: the time is over", file=sys.stderr)
            return 124
        if not select.select([terminal], [], [], 1)[0]:
            continue
        try:
            data = os.read(terminal, 4096)
        except OSError:  # the command closed the terminal
            data = b""
        if not data:
            break
        seen += data
        sys.stdout.buffer.write(data)
        sys.stdout.buffer.flush()
        if questions and (at := seen.find(questions[0][0].encode(), start)) >= 0:
            start = at + len(questions[0][0])
            time.sleep(1)  # the prompt shows before the echo is off
            os.write(terminal, answer_of(questions.pop(0)[1], seen) + b"\n")
    code = os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1])
    if questions:
        print(f"\nanswer.py: the command never asked: {questions[0][0]}", file=sys.stderr)
        return code or 1
    return code


sys.exit(main())
