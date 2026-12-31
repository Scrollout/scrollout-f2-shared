def close(values):
    for value in values:
        try:
            value.close()
        finally:
            continue
