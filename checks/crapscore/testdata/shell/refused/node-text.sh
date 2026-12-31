# The interpreter is not the first word of the command.
docker exec box node --input-type=module --eval \
  'console.log("one")'
