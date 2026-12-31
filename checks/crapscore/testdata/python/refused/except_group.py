def grouped(action):
    try:
        return action()
    except* ValueError:
        print("wrong value")
