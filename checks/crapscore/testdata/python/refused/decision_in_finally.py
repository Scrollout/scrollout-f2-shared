def close(log, n):
    try:
        return n
    finally:
        if n:
            log.append(n)
