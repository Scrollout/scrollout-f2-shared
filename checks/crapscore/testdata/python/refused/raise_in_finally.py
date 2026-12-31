def close(value):
    try:
        value.close()
    finally:
        raise ValueError("always")
